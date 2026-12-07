package output

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// File is one file of a markdown directory report ([Options.MarkdownDir]).
type File struct {
	// Name is the path of the file inside the report directory, with '/' as separator, such as "index.md" or
	// "ns-a/pod-x.md". It must be relative and stay inside the directory; missing subdirectories are created.
	Name string
	// Render writes the content of the file.
	Render func(w io.Writer) error
}

// WriteDir writes a markdown directory report (design §4.4): every file in files, in order, into the report
// directory Target.Dir.
//
// The directory is created exclusively, so a directory that appeared since [Resolve] is never written into; in
// that case the report goes to a new temporary directory next to it (or in [os.TempDir] when that directory can't
// be written to), a warning goes to stderr and redirected is true: the caller exits with [ExitRedirected]. On
// success "Report saved: <dir>" goes to stderr and saved is the directory written. If a file fails, the directory
// this call created is removed with everything in it.
//
// With -o - every file is written to stdout in order, as one document, and saved is "-". Links between the files
// do not resolve in that document.
func (t Target) WriteDir(files []File) (saved string, redirected bool, err error) {
	if !t.DirReport() {
		return "", false, errors.New("output: WriteDir called for a report that is not a directory report")
	}
	for _, f := range files {
		if err := checkFileName(f.Name); err != nil {
			return "", false, err
		}
	}
	if t.Stdout {
		for _, f := range files {
			if err := f.Render(t.stdout); err != nil {
				return "", false, err
			}
		}
		return "-", false, nil
	}
	if t.Dir == "" {
		return "", false, errors.New("output: WriteDir called on a Target that Resolve did not return")
	}

	saved, redirected, err = makeReportDir(t.Dir, t.fileMode)
	if err != nil {
		return "", false, err
	}
	for _, f := range files {
		if err := writeDirFile(saved, f, t.fileMode); err != nil {
			_ = os.RemoveAll(saved)
			return "", false, err
		}
	}
	if redirected {
		_, _ = fmt.Fprintf(t.stderr, "warning: report directory %s appeared during the run; report saved to %s instead\n", t.Dir, saved)
	} else {
		_, _ = fmt.Fprintf(t.stderr, "Report saved: %s\n", saved)
	}
	return saved, redirected, nil
}

// checkFileName rejects names that are empty, absolute or leave the report directory.
func checkFileName(name string) error {
	clean := path.Clean(name)
	if name == "" || clean == "." || path.IsAbs(name) || filepath.IsAbs(name) || filepath.VolumeName(name) != "" ||
		clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(name, `\`) {
		return fmt.Errorf("output: invalid file name %q in a directory report", name)
	}
	return nil
}

// makeReportDir creates dir exclusively; if it exists, it creates a temporary directory instead. The mode follows
// writeFile: an explicit FileMode is set exactly, zero gives 0755 less the umask; os.MkdirTemp creates 0700, so a
// temporary directory always gets its mode set.
func makeReportDir(dir string, mode os.FileMode) (saved string, redirected bool, err error) {
	err = os.Mkdir(dir, dirMode(mode))
	if err == nil {
		if mode != 0 {
			if err := os.Chmod(dir, dirMode(mode)); err != nil {
				_ = os.Remove(dir)
				return "", false, fmt.Errorf("cannot set the mode of report directory %s: %w", dir, err)
			}
		}
		return dir, false, nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return "", false, fmt.Errorf("cannot create report directory %s: %w", dir, err)
	}

	pattern := filepath.Base(dir) + "-*"
	tmp, err := os.MkdirTemp(filepath.Dir(dir), pattern)
	if err != nil {
		tmp, err = os.MkdirTemp(os.TempDir(), pattern)
		if err != nil {
			return "", false, fmt.Errorf("report directory %s appeared during the run and the report could not be saved to %s either: %w",
				dir, filepath.Join(os.TempDir(), pattern), err)
		}
	}
	_ = os.Chmod(tmp, dirMode(mode))
	return tmp, true, nil
}

// writeDirFile writes one file of a directory report below root, creating its parent directories.
func writeDirFile(root string, f File, mode os.FileMode) error {
	target := filepath.Join(root, filepath.FromSlash(path.Clean(f.Name)))
	if err := os.MkdirAll(filepath.Dir(target), dirMode(mode)); err != nil {
		return fmt.Errorf("cannot create report directory %s: %w", filepath.Dir(target), err)
	}
	if mode != 0 {
		// MkdirAll applies the umask; set every directory between root and the file exactly.
		for d := filepath.Dir(target); d != root && strings.HasPrefix(d, root); d = filepath.Dir(d) {
			if err := os.Chmod(d, dirMode(mode)); err != nil {
				return fmt.Errorf("cannot set the mode of report directory %s: %w", d, err)
			}
		}
	}
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileModeOrDefault(mode))
	if err != nil {
		return fmt.Errorf("cannot create report file %s: %w", target, err)
	}
	if mode != 0 {
		if err := file.Chmod(mode); err != nil {
			_ = file.Close()
			return fmt.Errorf("cannot set the mode of report file %s: %w", target, err)
		}
	}
	return renderInto(file, f.Render)
}
