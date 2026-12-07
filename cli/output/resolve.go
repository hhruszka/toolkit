package output

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Target is where the report goes, as resolved by [Resolve].
type Target struct {
	// Format is the resolved report format.
	Format Format
	// Stdout is true for -o -.
	Stdout bool
	// Path is the report file of a single-file report; empty for stdout and for a multi-part report.
	Path string
	// Parts are the part files of a multi-part markdown report, in order; empty otherwise.
	Parts []string
	// Dir is the report directory of a markdown directory report ([Options.MarkdownDir]); empty for stdout and
	// for the other layouts.
	Dir string

	partCount int
	dirReport bool
	fileMode  os.FileMode
	stdout    io.Writer
	stderr    io.Writer
}

// MultiPart reports whether the report is a multi-part markdown report. With -o - it is still written in parts,
// all to stdout.
func (t Target) MultiPart() bool { return t.partCount > 0 }

// DirReport reports whether the report is a markdown directory report ([Options.MarkdownDir]). With -o - it is
// still written file by file, all to stdout.
func (t Target) DirReport() bool { return t.dirReport }

// Resolve runs the preflight (design §3.5 steps 1–4): it validates -f, resolves -o (stdout, extension fix or the
// default name for scope at now) and checks that the report directory is usable and that no report file exists
// yet. Every error it returns ends the run with [ExitError].
func Resolve(o Options, scope string, now time.Time) (Target, error) {
	supported, err := supportedFormats(o.Supported)
	if err != nil {
		return Target{}, err
	}
	if o.Name == "" {
		return Target{}, errors.New("output: Options.Name is empty")
	}

	// Step 1: the format.
	value := o.Format
	if strings.TrimSpace(value) == "" {
		value = FormatXLSX
	}
	format, ok := Lookup(value)
	if !ok || !containsFormat(supported, format) {
		return Target{}, fmt.Errorf("unsupported report format %q; supported formats: %s",
			strings.TrimSpace(value), strings.Join(names(supported), ", "))
	}

	if o.MarkdownDir && len(o.MarkdownParts) > 0 {
		return Target{}, errors.New("output: Options.MarkdownDir and Options.MarkdownParts are mutually exclusive")
	}

	t := Target{Format: format, stdout: o.Stdout, stderr: o.Stderr, fileMode: o.FileMode}
	if t.stdout == nil {
		t.stdout = os.Stdout
	}
	if t.stderr == nil {
		t.stderr = os.Stderr
	}
	multi := format.Name == FormatMarkdown && len(o.MarkdownParts) > 0
	if multi {
		t.partCount = len(o.MarkdownParts)
	}
	t.dirReport = format.Name == FormatMarkdown && o.MarkdownDir

	// Step 2: the path.
	if o.Output == "-" {
		if !format.Text() {
			var text []string
			for _, f := range supported {
				if f.Text() {
					text = append(text, f.Name)
				}
			}
			return Target{}, fmt.Errorf("the %s format cannot be written to stdout (-o -); use -o <file>, or -f %s",
				format.Name, strings.Join(text, "|"))
		}
		t.Stdout = true
		return t, nil
	}

	if t.dirReport {
		dir := defaultStem(o.Name, scope, now)
		if o.Output != "" {
			stem, ext, err := splitPath(o.Output)
			if err != nil {
				return Target{}, err
			}
			if !format.accepts(ext) {
				stem += ext
			}
			dir = filepath.Clean(stem)
		}
		if err := checkDir(filepath.Dir(dir)); err != nil {
			return Target{}, err
		}
		if _, err := os.Lstat(dir); err == nil {
			return Target{}, fmt.Errorf("report directory %s already exists; remove it or choose another path with -o", dir)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Target{}, fmt.Errorf("cannot check report directory %s: %w", dir, err)
		}
		t.Dir = dir
		return t, nil
	}

	var paths []string
	switch {
	case o.Output == "" && multi:
		paths = partPaths(defaultStem(o.Name, scope, now), o.MarkdownParts)
	case o.Output == "":
		paths = []string{DefaultName(o.Name, scope, format.Ext(), now)}
	default:
		stem, ext, err := splitPath(o.Output)
		if err != nil {
			return Target{}, err
		}
		switch {
		case multi:
			if !format.accepts(ext) {
				stem += ext
			}
			paths = partPaths(stem, o.MarkdownParts)
		case ext == "", !format.accepts(ext):
			paths = []string{filepath.Clean(stem + format.Ext())}
		default:
			paths = []string{filepath.Clean(stem + ext)}
		}
	}

	// Step 3: the directory (all parts share it).
	if err := checkDir(filepath.Dir(paths[0])); err != nil {
		return Target{}, err
	}

	// Step 4: no report file exists yet.
	for _, p := range paths {
		if _, err := os.Lstat(p); err == nil {
			return Target{}, fmt.Errorf("report file %s already exists; remove it or choose another path with -o", p)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Target{}, fmt.Errorf("cannot check report file %s: %w", p, err)
		}
	}

	if multi {
		t.Parts = paths
	} else {
		t.Path = paths[0]
	}
	return t, nil
}

// splitPath splits an -o path into the path without its extension and the extension, rejecting a missing file
// name and a bare format name.
func splitPath(out string) (stem, ext string, err error) {
	base := filepath.Base(out)
	if strings.HasSuffix(out, "/") || strings.HasSuffix(out, string(filepath.Separator)) || base == "." || base == ".." {
		return "", "", fmt.Errorf("missing file name in report path %q", out)
	}
	ext = filepath.Ext(base)
	if ext == "" {
		if f, ok := Lookup(base); ok {
			return "", "", fmt.Errorf("-o takes a file path, not a report format; to choose the format use -f %s", f.Name)
		}
	}
	if strings.TrimSuffix(base, ext) == "" {
		return "", "", fmt.Errorf("missing file name in report path %q", out)
	}
	return strings.TrimSuffix(out, ext), ext, nil
}

func partPaths(stem string, slugs []string) []string {
	paths := make([]string, len(slugs))
	for i, slug := range slugs {
		paths[i] = filepath.Clean(fmt.Sprintf("%s_%d-of-%d-%s.md", stem, i+1, len(slugs), slug))
	}
	return paths
}

func checkDir(dir string) error {
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("report directory %s does not exist", dir)
	case err != nil:
		return fmt.Errorf("cannot access report directory %s: %w", dir, err)
	case !info.IsDir():
		return fmt.Errorf("report directory %s is not a directory", dir)
	}
	probe, err := os.CreateTemp(dir, ".write-check-*")
	if err != nil {
		return fmt.Errorf("report directory %s is not writable", dir)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

func supportedFormats(supported []string) ([]Format, error) {
	if len(supported) == 0 {
		return nil, errors.New("output: Options.Supported is empty")
	}
	out := make([]Format, 0, len(supported))
	for _, s := range supported {
		f, ok := Lookup(s)
		if !ok {
			return nil, fmt.Errorf("output: unknown format %q in Options.Supported", s)
		}
		if !containsFormat(out, f) {
			out = append(out, f)
		}
	}
	return out, nil
}

func containsFormat(list []Format, f Format) bool {
	for _, g := range list {
		if g.Name == f.Name {
			return true
		}
	}
	return false
}

func names(list []Format) []string {
	out := make([]string, len(list))
	for i, f := range list {
		out[i] = f.Name
	}
	return out
}
