package output

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func dirOpts(format, out string) Options {
	o := opts(format, out)
	o.MarkdownDir = true
	return o
}

func dirFiles() []File {
	return []File{
		{Name: "index.md", Render: render("# index\n")},
		{Name: "ns-a/pod-x.md", Render: render("# pod-x\n")},
		{Name: "ns-a/pod-y.md", Render: render("# pod-y\n")},
	}
}

func TestResolveDirReport(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("reports", 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ format, out, want string }{
		{"md", "", "test-report-" + fixedStamp},
		{"md", "reports/run", filepath.Join("reports", "run")},
		{"markdown", "reports/run.md", filepath.Join("reports", "run")},
		{"md", "reports/run.markdown", filepath.Join("reports", "run")},
		{"md", "reports/run.v2", filepath.Join("reports", "run.v2")},
	}
	for _, c := range cases {
		target := mustResolve(t, dirOpts(c.format, c.out))
		if !target.DirReport() || target.Dir != c.want || target.Path != "" || len(target.Parts) != 0 {
			t.Errorf("-f %s -o %q: DirReport=%v Dir=%q Path=%q Parts=%v; want Dir %q", c.format, c.out,
				target.DirReport(), target.Dir, target.Path, target.Parts, c.want)
		}
	}

	// Other formats ignore MarkdownDir.
	target := mustResolve(t, dirOpts("json", "reports/run"))
	if target.DirReport() || target.Path != filepath.Join("reports", "run.json") {
		t.Errorf("-f json with MarkdownDir: DirReport=%v Path=%q", target.DirReport(), target.Path)
	}
}

func TestResolveDirReportErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("taken", 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Resolve(dirOpts("md", "taken"), "", fixedNow)
	wantErr(t, err, "report directory taken already exists; remove it or choose another path with -o")

	if err := os.WriteFile("file", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = Resolve(dirOpts("md", "file.md"), "", fixedNow)
	wantErr(t, err, "report directory file already exists; remove it or choose another path with -o")

	_, err = Resolve(dirOpts("md", "md"), "", fixedNow)
	wantErr(t, err, "-o takes a file path, not a report format; to choose the format use -f md")

	_, err = Resolve(dirOpts("md", "missing/run"), "", fixedNow)
	wantErr(t, err, "report directory missing does not exist")

	o := dirOpts("md", "")
	o.MarkdownParts = []string{"a"}
	if _, err := Resolve(o, "", fixedNow); err == nil {
		t.Error("MarkdownDir with MarkdownParts: no error")
	}
}

func TestWriteDir(t *testing.T) {
	t.Chdir(t.TempDir())
	o := dirOpts("md", "run")
	_, stderr := streams(o)
	target := mustResolve(t, o)

	saved, redirected, err := target.WriteDir(dirFiles())
	if err != nil || redirected || saved != "run" {
		t.Fatalf("WriteDir = %q, %v, %v", saved, redirected, err)
	}
	if got := readFile(t, filepath.Join("run", "ns-a", "pod-y.md")); got != "# pod-y\n" {
		t.Errorf("pod-y.md = %q", got)
	}
	if got := readFile(t, filepath.Join("run", "index.md")); got != "# index\n" {
		t.Errorf("index.md = %q", got)
	}
	if got := stderr.String(); got != "Report saved: run\n" {
		t.Errorf("stderr = %q", got)
	}
}

func TestWriteDirFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not enforced on Windows")
	}
	t.Chdir(t.TempDir())
	o := dirOpts("md", "run")
	o.FileMode = 0o600
	target := mustResolve(t, o)
	if _, _, err := target.WriteDir(dirFiles()); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{
		"run":                                    0o700,
		filepath.Join("run", "ns-a"):             0o700,
		filepath.Join("run", "index.md"):         0o600,
		filepath.Join("run", "ns-a", "pod-x.md"): 0o600,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: mode %o, want %o", path, got, want)
		}
	}
}

func TestWriteFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not enforced on Windows")
	}
	t.Chdir(t.TempDir())
	o := opts("json", "r")
	o.FileMode = 0o600
	target := mustResolve(t, o)
	saved, _, err := target.Write(render("{}"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(saved)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("mode %o, want 600", got)
	}

	// The temporary-file fallback keeps the mode too.
	o = opts("json", "r2")
	o.FileMode = 0o600
	target = mustResolve(t, o)
	if err := os.WriteFile(target.Path, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	saved, redirected, err := target.Write(render("{}"))
	if err != nil || !redirected {
		t.Fatalf("Write = %q, %v, %v", saved, redirected, err)
	}
	info, err = os.Stat(saved)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("temporary file mode %o, want 600", got)
	}
}

func TestWriteDirAppearedDuringRun(t *testing.T) {
	t.Chdir(t.TempDir())
	o := dirOpts("md", "run")
	_, stderr := streams(o)
	target := mustResolve(t, o)
	if err := os.Mkdir("run", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("run", "theirs"), []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}

	saved, redirected, err := target.WriteDir(dirFiles())
	if err != nil || !redirected {
		t.Fatalf("WriteDir = %q, %v, %v", saved, redirected, err)
	}
	if filepath.Dir(saved) != "." || !strings.HasPrefix(filepath.Base(saved), "run-") {
		t.Errorf("temporary directory %q, want run-* next to the target", saved)
	}
	if got := readFile(t, filepath.Join(saved, "ns-a", "pod-x.md")); got != "# pod-x\n" {
		t.Errorf("pod-x.md in %s = %q", saved, got)
	}
	entries, _ := os.ReadDir("run")
	if len(entries) != 1 || readFile(t, filepath.Join("run", "theirs")) != "theirs" {
		t.Errorf("the existing directory was changed: %v", entries)
	}
	want := "warning: report directory run appeared during the run; report saved to " + saved + " instead\n"
	if stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

func TestWriteDirTempFallback(t *testing.T) {
	skipIfNoChmod(t)
	t.Chdir(t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	if err := os.Mkdir("out", 0o755); err != nil {
		t.Fatal(err)
	}
	target := mustResolve(t, dirOpts("md", "out/run"))
	if err := os.Mkdir(filepath.Join("out", "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	readOnly(t, "out")

	saved, redirected, err := target.WriteDir(dirFiles())
	if err != nil || !redirected {
		t.Fatalf("WriteDir = %q, %v, %v", saved, redirected, err)
	}
	if filepath.Dir(saved) != filepath.Clean(os.TempDir()) {
		t.Errorf("saved to %q, want a directory in %s", saved, os.TempDir())
	}
}

func TestWriteDirErrorRemovesDir(t *testing.T) {
	t.Chdir(t.TempDir())
	target := mustResolve(t, dirOpts("md", "run"))
	boom := errors.New("boom")
	files := append(dirFiles(), File{Name: "ns-b/pod-z.md", Render: func(io.Writer) error { return boom }})

	if _, _, err := target.WriteDir(files); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if _, err := os.Stat("run"); !os.IsNotExist(err) {
		t.Errorf("report directory left behind after a failed render: %v", err)
	}
}

func TestWriteDirRejectsBadNames(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"", ".", "..", "../x.md", "a/../../x.md", "/etc/x.md", `a\b.md`} {
		target := mustResolve(t, dirOpts("md", "run"))
		_, _, err := target.WriteDir([]File{{Name: name, Render: render("x")}})
		if err == nil {
			t.Errorf("name %q: no error", name)
		}
		if _, err := os.Stat("run"); !os.IsNotExist(err) {
			t.Fatalf("name %q: directory created before the names were checked", name)
		}
	}
}

func TestWriteDirStdout(t *testing.T) {
	o := dirOpts("md", "-")
	stdout, stderr := streams(o)
	target := mustResolve(t, o)
	if !target.DirReport() || !target.Stdout {
		t.Fatalf("DirReport=%v Stdout=%v", target.DirReport(), target.Stdout)
	}
	saved, redirected, err := target.WriteDir(dirFiles())
	if err != nil || redirected || saved != "-" {
		t.Fatalf("WriteDir = %q, %v, %v", saved, redirected, err)
	}
	if got := stdout.String(); got != "# index\n# pod-x\n# pod-y\n" {
		t.Errorf("stdout = %q", got)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want nothing", stderr.String())
	}
}

func TestWriteDirMisuse(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := mustResolve(t, dirOpts("md", "run"))
	if _, _, err := dir.Write(render("x")); err == nil {
		t.Error("Write on a directory report: no error")
	}
	if _, _, err := dir.WriteParts(func(int, io.Writer) error { return nil }); err == nil {
		t.Error("WriteParts on a directory report: no error")
	}
	file := mustResolve(t, opts("md", "r"))
	if _, _, err := file.WriteDir(dirFiles()); err == nil {
		t.Error("WriteDir on a single-file report: no error")
	}
}
