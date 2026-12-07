package output

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Write writes a single-file report (design §3.5 steps 5–6). render is called once with the destination.
//
// With -o - the report goes to stdout and saved is "-". Otherwise the report file is created exclusively, so a file
// that appeared since [Resolve] is never overwritten; in that case the report is saved to a temporary file next to
// it (or in [os.TempDir] when that directory can't be written to), a warning goes to stderr and redirected is true:
// the caller exits with [ExitRedirected]. On success "Report saved: <path>" goes to stderr. If render fails, the
// partial file is removed and render's error is returned.
func (t Target) Write(render func(w io.Writer) error) (saved string, redirected bool, err error) {
	if t.MultiPart() {
		return "", false, errors.New("output: Write called for a multi-part report; use WriteParts")
	}
	if t.DirReport() {
		return "", false, errors.New("output: Write called for a directory report; use WriteDir")
	}
	if t.Stdout {
		return "-", false, render(t.stdout)
	}
	if t.Path == "" {
		return "", false, errors.New("output: Write called on a Target that Resolve did not return")
	}
	saved, redirected, err = writeFile(t.Path, t.fileMode, render)
	if err != nil {
		return "", false, err
	}
	t.report(t.Path, saved, redirected)
	return saved, redirected, nil
}

// WriteParts writes a report part by part; render is called once per part with its index (from 0) and destination.
// For a multi-part markdown report each part goes to its own file (Target.Parts), with the same exclusive create and
// temporary-file fallback as [Target.Write], applied per part; saved lists the files written, in order, and
// redirected is true if any part went to a temporary file. If a part fails, every file written by this call is
// removed. With -o - all parts are written to stdout in order, as one document, and saved is ["-"]. A single-file
// target is written as one part.
func (t Target) WriteParts(render func(part int, w io.Writer) error) (saved []string, redirected bool, err error) {
	if t.DirReport() {
		return nil, false, errors.New("output: WriteParts called for a directory report; use WriteDir")
	}
	if t.Stdout {
		n := max(t.partCount, 1)
		for i := range n {
			if err := render(i, t.stdout); err != nil {
				return nil, false, err
			}
		}
		return []string{"-"}, false, nil
	}
	if !t.MultiPart() {
		path, red, err := t.Write(func(w io.Writer) error { return render(0, w) })
		if err != nil {
			return nil, false, err
		}
		return []string{path}, red, nil
	}

	type result struct {
		target, saved string
		redirected    bool
	}
	results := make([]result, 0, len(t.Parts))
	for i, p := range t.Parts {
		s, red, err := writeFile(p, t.fileMode, func(w io.Writer) error { return render(i, w) })
		if err != nil {
			for _, r := range results {
				_ = os.Remove(r.saved)
			}
			return nil, false, err
		}
		results = append(results, result{p, s, red})
	}
	for _, r := range results {
		t.report(r.target, r.saved, r.redirected)
		saved = append(saved, r.saved)
		redirected = redirected || r.redirected
	}
	return saved, redirected, nil
}

// report prints the standard result line for one file to stderr.
func (t Target) report(target, saved string, redirected bool) {
	if redirected {
		_, _ = fmt.Fprintf(t.stderr, "warning: report file %s appeared during the run; report saved to %s instead\n", target, saved)
		return
	}
	_, _ = fmt.Fprintf(t.stderr, "Report saved: %s\n", saved)
}

// writeFile creates path exclusively and renders into it; if path exists, it falls back to a temporary file.
// mode is Options.FileMode: zero creates the file with 0644 less the umask; any other value is set exactly,
// whatever the umask.
func writeFile(path string, mode os.FileMode, render func(io.Writer) error) (saved string, redirected bool, err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileModeOrDefault(mode))
	if err == nil {
		if mode != 0 {
			if err := f.Chmod(mode); err != nil {
				_ = f.Close()
				_ = os.Remove(path)
				return "", false, fmt.Errorf("cannot set the mode of report file %s: %w", path, err)
			}
		}
		return path, false, renderInto(f, render)
	}
	if !errors.Is(err, fs.ErrExist) {
		return "", false, fmt.Errorf("cannot create report file %s: %w", path, err)
	}

	dir := filepath.Dir(path)
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	pattern := strings.TrimSuffix(base, ext) + "-*" + ext

	f, err = os.CreateTemp(dir, pattern)
	if err != nil {
		f, err = os.CreateTemp(os.TempDir(), pattern)
		if err != nil {
			return "", false, fmt.Errorf("report file %s appeared during the run and the report could not be saved to %s either: %w",
				path, filepath.Join(os.TempDir(), pattern), err)
		}
	}
	_ = f.Chmod(fileModeOrDefault(mode))
	if err := renderInto(f, render); err != nil {
		return "", false, err
	}
	return f.Name(), true, nil
}

// renderInto renders into f and closes it, removing the file if either step fails.
func renderInto(f *os.File, render func(io.Writer) error) error {
	err := render(f)
	if cerr := f.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("cannot write report file %s: %w", f.Name(), cerr)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

func fileModeOrDefault(mode os.FileMode) os.FileMode {
	if mode == 0 {
		return 0o644
	}
	return mode
}

// dirMode is the permission of a directory that holds report files of the given mode: the file mode plus search
// (x) wherever read is granted, so 0600 gives 0700 and 0644 gives 0755.
func dirMode(mode os.FileMode) os.FileMode {
	mode = fileModeOrDefault(mode)
	return mode | (mode&0o444)>>2
}
