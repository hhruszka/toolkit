package output

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/pflag"
)

var (
	allFormats = []string{FormatXLSX, FormatText, FormatJSON, FormatMarkdown, FormatCSV, FormatLLM}
	minFormats = []string{FormatXLSX, FormatText, FormatJSON, FormatMarkdown}
	// fixedNow is 2026-11-27 14:05:09 UTC, given in a non-UTC zone.
	fixedNow = time.Date(2026, 11, 27, 15, 5, 9, 0, time.FixedZone("CET", 3600))
)

const fixedStamp = "2026-11-27_14-05-09_UTC"

func opts(format, out string) Options {
	return Options{Format: format, Output: out, Supported: allFormats, Name: "test-report",
		Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
}

func mustResolve(t *testing.T, o Options) Target {
	t.Helper()
	target, err := Resolve(o, "", fixedNow)
	if err != nil {
		t.Fatalf("Resolve(%q, %q): %v", o.Format, o.Output, err)
	}
	return target
}

func wantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %q, got nil", want)
	}
	if err.Error() != want {
		t.Fatalf("error text\n got: %s\nwant: %s", err.Error(), want)
	}
}

// skipIfNoChmod skips tests that rely on a read-only directory rejecting writes.
func skipIfNoChmod(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions are not enforced on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
}

func readOnly(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

func TestLookupAliases(t *testing.T) {
	cases := map[string]string{
		"xlsx": FormatXLSX, "xls": FormatXLSX, "XLSX": FormatXLSX, " xls ": FormatXLSX,
		"text": FormatText, "txt": FormatText, "TXT": FormatText,
		"json": FormatJSON, "md": FormatMarkdown, "markdown": FormatMarkdown, "Markdown": FormatMarkdown,
		"csv": FormatCSV, "llm": FormatLLM,
	}
	for in, want := range cases {
		f, ok := Lookup(in)
		if !ok || f.Name != want {
			t.Errorf("Lookup(%q) = %q, %v; want %q", in, f.Name, ok, want)
		}
	}
	for _, in := range []string{"", "pdf", "yaml", "x"} {
		if _, ok := Lookup(in); ok {
			t.Errorf("Lookup(%q) found a format", in)
		}
	}
}

func TestRegistry(t *testing.T) {
	want := []struct {
		name string
		ext  string
		text bool
	}{
		{"xlsx", ".xlsx", false}, {"text", ".txt", true}, {"json", ".json", true},
		{"md", ".md", true}, {"csv", ".csv", true}, {"llm", ".json", true},
	}
	got := Formats()
	if len(got) != len(want) {
		t.Fatalf("got %d formats, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Name != w.name || got[i].Ext() != w.ext || got[i].Text() != w.text {
			t.Errorf("format %d = %s %s %v; want %s %s %v", i, got[i].Name, got[i].Ext(), got[i].Text(), w.name, w.ext, w.text)
		}
	}
	got[0].Extensions[0] = ".changed"
	if registry[0].Extensions[0] != ".xlsx" {
		t.Error("Formats returned the registry itself, not a copy")
	}
}

func TestResolveFormat(t *testing.T) {
	t.Chdir(t.TempDir())
	cases := []struct{ in, want string }{
		{"", "xlsx"}, {"xlsx", "xlsx"}, {"xls", "xlsx"}, {"text", "text"}, {"txt", "text"}, {" TXT ", "text"},
		{"json", "json"}, {"md", "md"}, {"markdown", "md"}, {"csv", "csv"}, {"llm", "llm"},
	}
	for _, c := range cases {
		target := mustResolve(t, opts(c.in, ""))
		if target.Format.Name != c.want {
			t.Errorf("-f %q resolved to %q, want %q", c.in, target.Format.Name, c.want)
		}
	}
}

func TestResolveUnsupportedFormat(t *testing.T) {
	o := opts("pdf", "r")
	_, err := Resolve(o, "", fixedNow)
	wantErr(t, err, `unsupported report format "pdf"; supported formats: xlsx, text, json, md, csv, llm`)

	o = opts("llm", "r")
	o.Supported = minFormats
	_, err = Resolve(o, "", fixedNow)
	wantErr(t, err, `unsupported report format "llm"; supported formats: xlsx, text, json, md`)
}

func TestResolveExtension(t *testing.T) {
	dir := t.TempDir()
	cases := []struct{ format, out, want string }{
		{"xlsx", "r", "r.xlsx"},
		{"xlsx", "r.txt", "r.xlsx"},
		{"xlsx", "r.xls", "r.xlsx"},
		{"xlsx", "r.", "r.xlsx"},
		{"xlsx", "r.XLSX", "r.XLSX"},
		{"text", "r", "r.txt"},
		{"text", "r.text", "r.text"},
		{"txt", "r.txt", "r.txt"},
		{"text", "r.md", "r.txt"},
		{"json", "r", "r.json"},
		{"json", "r.v2", "r.json"},
		{"md", "r", "r.md"},
		{"markdown", "r.markdown", "r.markdown"},
		{"md", "r.txt", "r.md"},
		{"csv", "r.xlsx", "r.csv"},
		{"llm", "r", "r.json"},
		{"llm", "r.json", "r.json"},
		{"text", "json.report", "json.txt"},
	}
	for _, c := range cases {
		target := mustResolve(t, opts(c.format, filepath.Join(dir, c.out)))
		if want := filepath.Join(dir, c.want); target.Path != want || target.Stdout {
			t.Errorf("-f %s -o %s: path %q, want %q", c.format, c.out, target.Path, want)
		}
	}
}

func TestResolveRelativePath(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	target := mustResolve(t, opts("json", "./sub/r"))
	if want := filepath.Join("sub", "r.json"); target.Path != want {
		t.Errorf("path %q, want %q", target.Path, want)
	}
	// A file literally named "-" is written as ./-.
	target = mustResolve(t, opts("text", "./-"))
	if target.Stdout || target.Path != "-.txt" {
		t.Errorf("-o ./-: stdout %v path %q, want a file -.txt", target.Stdout, target.Path)
	}
}

func TestResolveStdout(t *testing.T) {
	for _, f := range []string{"text", "txt", "json", "md", "markdown", "csv", "llm"} {
		target := mustResolve(t, opts(f, "-"))
		if !target.Stdout || target.Path != "" {
			t.Errorf("-f %s -o -: stdout %v path %q", f, target.Stdout, target.Path)
		}
	}
	for _, f := range []string{"xlsx", "xls", ""} {
		_, err := Resolve(opts(f, "-"), "", fixedNow)
		wantErr(t, err, "the xlsx format cannot be written to stdout (-o -); use -o <file>, or -f text|json|md|csv|llm")
	}
	o := opts("", "-")
	o.Supported = []string{FormatXLSX, FormatText, FormatCSV, FormatJSON, FormatMarkdown}
	_, err := Resolve(o, "", fixedNow)
	wantErr(t, err, "the xlsx format cannot be written to stdout (-o -); use -o <file>, or -f text|csv|json|md")
}

func TestResolveBareFormatName(t *testing.T) {
	t.Chdir(t.TempDir())
	cases := map[string]string{
		"json": "json", "markdown": "md", "./txt": "text", "./md": "md", "XLSX": "xlsx", "xls": "xlsx",
		"csv": "csv", "llm": "llm", filepath.Join("sub", "text"): "text",
	}
	for out, f := range cases {
		_, err := Resolve(opts("text", out), "", fixedNow)
		wantErr(t, err, "-o takes a file path, not a report format; to choose the format use -f "+f)
	}
}

func TestResolveMissingFileName(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, out := range []string{".md", "dir/", ".", "..", "./.txt"} {
		_, err := Resolve(opts("md", out), "", fixedNow)
		wantErr(t, err, `missing file name in report path "`+out+`"`)
	}
}

func TestResolveDirectory(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	_, err := Resolve(opts("json", filepath.Join(missing, "r")), "", fixedNow)
	wantErr(t, err, "report directory "+missing+" does not exist")

	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = Resolve(opts("json", filepath.Join(file, "r")), "", fixedNow)
	wantErr(t, err, "report directory "+file+" is not a directory")

	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("preflight left files behind: %v", entries)
	}
}

func TestResolveDirectoryNotWritable(t *testing.T) {
	skipIfNoChmod(t)
	dir := filepath.Join(t.TempDir(), "ro")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	readOnly(t, dir)
	_, err := Resolve(opts("json", filepath.Join(dir, "r")), "", fixedNow)
	wantErr(t, err, "report directory "+dir+" is not writable")
}

func TestResolveExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "r.json")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{"r", "r.json"} {
		_, err := Resolve(opts("json", filepath.Join(dir, out)), "", fixedNow)
		wantErr(t, err, "report file "+path+" already exists; remove it or choose another path with -o")
	}

	o := opts("md", filepath.Join(dir, "m"))
	o.MarkdownParts = []string{"summary", "images", "secrets"}
	part := filepath.Join(dir, "m_2-of-3-images.md")
	if err := os.WriteFile(part, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Resolve(o, "", fixedNow)
	wantErr(t, err, "report file "+part+" already exists; remove it or choose another path with -o")
}

func TestResolveDefaultName(t *testing.T) {
	t.Chdir(t.TempDir())
	cases := []struct{ format, scope, want string }{
		{"", "", "test-report-" + fixedStamp + ".xlsx"},
		{"text", "kube-system", "test-report-kube-system-" + fixedStamp + ".txt"},
		{"llm", "host1", "test-report-host1-" + fixedStamp + ".json"},
		{"markdown", "", "test-report-" + fixedStamp + ".md"},
	}
	for _, c := range cases {
		target, err := Resolve(opts(c.format, ""), c.scope, fixedNow)
		if err != nil {
			t.Fatal(err)
		}
		if target.Path != c.want {
			t.Errorf("-f %q scope %q: %q, want %q", c.format, c.scope, target.Path, c.want)
		}
	}
	if err := os.WriteFile("test-report-"+fixedStamp+".xlsx", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Resolve(opts("", ""), "", fixedNow)
	wantErr(t, err, "report file test-report-"+fixedStamp+".xlsx already exists; remove it or choose another path with -o")
}

func TestResolveMultiPart(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	parts := []string{"summary", "images"}
	cases := []struct{ format, out string }{
		{"md", "r"}, {"md", "r.md"}, {"markdown", "r.markdown"}, {"md", "r.MD"},
	}
	for _, c := range cases {
		o := opts(c.format, filepath.Join(dir, c.out))
		o.MarkdownParts = parts
		target := mustResolve(t, o)
		want := []string{filepath.Join(dir, "r_1-of-2-summary.md"), filepath.Join(dir, "r_2-of-2-images.md")}
		if !target.MultiPart() || target.Path != "" || !slices.Equal(target.Parts, want) {
			t.Errorf("-o %s: parts %v, want %v", c.out, target.Parts, want)
		}
	}

	o := opts("md", "")
	o.MarkdownParts = parts
	target, err := Resolve(o, "ns", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"test-report-ns-" + fixedStamp + "_1-of-2-summary.md", "test-report-ns-" + fixedStamp + "_2-of-2-images.md"}
	if !slices.Equal(target.Parts, want) {
		t.Errorf("default parts %v, want %v", target.Parts, want)
	}

	// Parts only apply to md.
	o = opts("json", "r")
	o.MarkdownParts = parts
	if target := mustResolve(t, o); target.MultiPart() || target.Path != "r.json" {
		t.Errorf("-f json with parts: multi %v path %q", target.MultiPart(), target.Path)
	}
}

func TestResolveProgrammerErrors(t *testing.T) {
	o := opts("", "r")
	o.Supported = nil
	if _, err := Resolve(o, "", fixedNow); err == nil {
		t.Error("empty Supported accepted")
	}
	o = opts("", "r")
	o.Supported = []string{"xlsx", "pdf"}
	if _, err := Resolve(o, "", fixedNow); err == nil {
		t.Error("unknown supported format accepted")
	}
	o = opts("", "r")
	o.Name = ""
	if _, err := Resolve(o, "", fixedNow); err == nil {
		t.Error("empty Name accepted")
	}
}

func render(content string) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func streams(o Options) (stdout, stderr *bytes.Buffer) {
	return o.Stdout.(*bytes.Buffer), o.Stderr.(*bytes.Buffer)
}

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()
	o := opts("json", filepath.Join(dir, "r"))
	target := mustResolve(t, o)
	saved, redirected, err := target.Write(render("{}"))
	if err != nil || redirected || saved != target.Path {
		t.Fatalf("Write: %q %v %v", saved, redirected, err)
	}
	if got := readFile(t, saved); got != "{}" {
		t.Errorf("content %q", got)
	}
	stdout, stderr := streams(o)
	if stdout.Len() != 0 || stderr.String() != "Report saved: "+saved+"\n" {
		t.Errorf("stdout %q stderr %q", stdout, stderr)
	}
}

func TestWriteStdout(t *testing.T) {
	o := opts("md", "-")
	saved, redirected, err := mustResolve(t, o).Write(render("# report\n"))
	if err != nil || redirected || saved != "-" {
		t.Fatalf("Write: %q %v %v", saved, redirected, err)
	}
	stdout, stderr := streams(o)
	if stdout.String() != "# report\n" || stderr.Len() != 0 {
		t.Errorf("stdout %q stderr %q", stdout, stderr)
	}
}

func TestWriteRenderErrorRemovesFile(t *testing.T) {
	dir := t.TempDir()
	o := opts("text", filepath.Join(dir, "r"))
	target := mustResolve(t, o)
	boom := errors.New("boom")
	_, _, err := target.Write(func(w io.Writer) error {
		_, _ = io.WriteString(w, "partial")
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(target.Path); !os.IsNotExist(err) {
		t.Errorf("partial file left behind: %v", err)
	}
	if _, stderr := streams(o); stderr.Len() != 0 {
		t.Errorf("stderr %q", stderr)
	}
}

func TestWriteFileAppearedDuringRun(t *testing.T) {
	dir := t.TempDir()
	o := opts("md", filepath.Join(dir, "r"))
	target := mustResolve(t, o)
	if err := os.WriteFile(target.Path, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	saved, redirected, err := target.Write(render("ours"))
	if err != nil || !redirected {
		t.Fatalf("Write: %q %v %v", saved, redirected, err)
	}
	if filepath.Dir(saved) != dir || !strings.HasPrefix(filepath.Base(saved), "r-") || filepath.Ext(saved) != ".md" {
		t.Errorf("temp file %q is not r-*.md next to the target", saved)
	}
	if readFile(t, target.Path) != "theirs" || readFile(t, saved) != "ours" {
		t.Error("original changed or report missing")
	}
	stdout, stderr := streams(o)
	want := "warning: report file " + target.Path + " appeared during the run; report saved to " + saved + " instead\n"
	if stdout.Len() != 0 || stderr.String() != want {
		t.Errorf("stdout %q\nstderr %q\nwant   %q", stdout, stderr, want)
	}
}

func TestWriteRenderErrorRemovesTempFile(t *testing.T) {
	dir := t.TempDir()
	target := mustResolve(t, opts("text", filepath.Join(dir, "r")))
	if err := os.WriteFile(target.Path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := target.Write(func(io.Writer) error { return errors.New("boom") }); err == nil {
		t.Fatal("no error")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("temp file left behind: %v", entries)
	}
}

func TestWriteTempDirFallback(t *testing.T) {
	skipIfNoChmod(t)
	dir := filepath.Join(t.TempDir(), "out")
	tmp := t.TempDir()
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	o := opts("csv", filepath.Join(dir, "r"))
	target := mustResolve(t, o)
	if err := os.WriteFile(target.Path, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	readOnly(t, dir)

	saved, redirected, err := target.Write(render("a,b\n"))
	if err != nil || !redirected {
		t.Fatalf("Write: %q %v %v", saved, redirected, err)
	}
	if filepath.Dir(saved) != tmp || !strings.HasPrefix(filepath.Base(saved), "r-") || filepath.Ext(saved) != ".csv" {
		t.Errorf("temp file %q is not r-*.csv in %s", saved, tmp)
	}
	if readFile(t, saved) != "a,b\n" || readFile(t, target.Path) != "theirs" {
		t.Error("report missing or original changed")
	}
	_, stderr := streams(o)
	if want := "warning: report file " + target.Path + " appeared during the run; report saved to " + saved + " instead\n"; stderr.String() != want {
		t.Errorf("stderr %q, want %q", stderr, want)
	}
}

func TestWriteTempFileFails(t *testing.T) {
	skipIfNoChmod(t)
	dir := filepath.Join(t.TempDir(), "out")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(t.TempDir(), "missing")
	t.Setenv("TMPDIR", tmp)
	o := opts("text", filepath.Join(dir, "r"))
	target := mustResolve(t, o)
	if err := os.WriteFile(target.Path, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	readOnly(t, dir)

	called := false
	_, redirected, err := target.Write(func(w io.Writer) error { called = true; return render("x")(w) })
	if err == nil || redirected || called {
		t.Fatalf("Write: redirected %v called %v err %v", redirected, called, err)
	}
	prefix := "report file " + target.Path + " appeared during the run and the report could not be saved to " +
		filepath.Join(tmp, "r-*.txt") + " either: "
	if !strings.HasPrefix(err.Error(), prefix) {
		t.Errorf("error %q\nwant prefix %q", err, prefix)
	}
	stdout, stderr := streams(o)
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("stdout %q stderr %q", stdout, stderr)
	}
	if readFile(t, target.Path) != "theirs" {
		t.Error("original changed")
	}
}

func TestWriteParts(t *testing.T) {
	dir := t.TempDir()
	o := opts("md", filepath.Join(dir, "r"))
	o.MarkdownParts = []string{"summary", "images", "secrets"}
	target := mustResolve(t, o)
	if _, _, err := target.Write(render("x")); err == nil {
		t.Error("Write accepted a multi-part target")
	}
	// The second part appears during the run.
	if err := os.WriteFile(target.Parts[1], []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	saved, redirected, err := target.WriteParts(func(i int, w io.Writer) error { return render(o.MarkdownParts[i])(w) })
	if err != nil || !redirected || len(saved) != 3 {
		t.Fatalf("WriteParts: %v %v %v", saved, redirected, err)
	}
	if saved[0] != target.Parts[0] || saved[2] != target.Parts[2] || saved[1] == target.Parts[1] {
		t.Errorf("saved %v, parts %v", saved, target.Parts)
	}
	for i, s := range saved {
		if got := readFile(t, s); got != o.MarkdownParts[i] {
			t.Errorf("part %d content %q", i, got)
		}
	}
	if readFile(t, target.Parts[1]) != "theirs" {
		t.Error("original part changed")
	}
	_, stderr := streams(o)
	want := "Report saved: " + saved[0] + "\n" +
		"warning: report file " + target.Parts[1] + " appeared during the run; report saved to " + saved[1] + " instead\n" +
		"Report saved: " + saved[2] + "\n"
	if stderr.String() != want {
		t.Errorf("stderr\n%s\nwant\n%s", stderr, want)
	}
}

func TestWritePartsErrorRemovesAll(t *testing.T) {
	dir := t.TempDir()
	o := opts("md", filepath.Join(dir, "r"))
	o.MarkdownParts = []string{"a", "b", "c"}
	target := mustResolve(t, o)
	_, _, err := target.WriteParts(func(i int, w io.Writer) error {
		if i == 2 {
			return errors.New("boom")
		}
		return render("ok")(w)
	})
	if err == nil {
		t.Fatal("no error")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("files left behind: %v", entries)
	}
}

func TestWritePartsStdout(t *testing.T) {
	o := opts("md", "-")
	o.MarkdownParts = []string{"a", "b"}
	target := mustResolve(t, o)
	saved, redirected, err := target.WriteParts(func(i int, w io.Writer) error { return render(o.MarkdownParts[i] + "\n")(w) })
	if err != nil || redirected || !slices.Equal(saved, []string{"-"}) {
		t.Fatalf("WriteParts: %v %v %v", saved, redirected, err)
	}
	stdout, stderr := streams(o)
	if stdout.String() != "a\nb\n" || stderr.Len() != 0 {
		t.Errorf("stdout %q stderr %q", stdout, stderr)
	}
}

func TestWritePartsSingleTarget(t *testing.T) {
	dir := t.TempDir()
	target := mustResolve(t, opts("md", filepath.Join(dir, "r")))
	saved, _, err := target.WriteParts(func(i int, w io.Writer) error { return render("only")(w) })
	if err != nil || len(saved) != 1 || readFile(t, saved[0]) != "only" {
		t.Fatalf("WriteParts: %v %v", saved, err)
	}
}

func TestDefaultName(t *testing.T) {
	cases := []struct{ prefix, scope, ext, want string }{
		{"cnf-test-report", "", ".xlsx", "cnf-test-report-" + fixedStamp + ".xlsx"},
		{"image-scan-report", "kube-system", "md", "image-scan-report-kube-system-" + fixedStamp + ".md"},
		{"helm-scan-report", "repo/chart", ".json", "helm-scan-report-repo_chart-" + fixedStamp + ".json"},
		{"ps-audit", `host\x: y`, ".csv", "ps-audit-host_x__y-" + fixedStamp + ".csv"},
		{"r", "", "", "r-" + fixedStamp},
	}
	for _, c := range cases {
		if got := DefaultName(c.prefix, c.scope, c.ext, fixedNow); got != c.want {
			t.Errorf("DefaultName(%q, %q, %q) = %q, want %q", c.prefix, c.scope, c.ext, got, c.want)
		}
	}
	if got := Timestamp(fixedNow); got != fixedStamp {
		t.Errorf("Timestamp = %q", got)
	}
}

func TestDates(t *testing.T) {
	if got := DisplayTime(fixedNow); got != "2026-11-27 14:05:09 UTC" {
		t.Errorf("DisplayTime = %q", got)
	}
	if got := MachineTime(fixedNow); got != "2026-11-27T14:05:09Z" {
		t.Errorf("MachineTime = %q", got)
	}
}

func TestEscapeMarkdownCell(t *testing.T) {
	cases := map[string]string{
		"plain":            "plain",
		"a|b":              `a\|b`,
		"`code`":           "\\`code\\`",
		"line1\nline2":     "line1<br>line2",
		"crlf\r\nend":      "crlf<br>end",
		"cr\rend":          "cr<br>end",
		"<script>&":        "&lt;script&gt;&amp;",
		`back\slash`:       `back\\slash`,
		`\|`:               `\\\|`,
		"ünïcode":          "ünïcode",
		"<br>":             "&lt;br&gt;",
		"x | `y`\n<z> & w": "x \\| \\`y\\`<br>&lt;z&gt; &amp; w",
	}
	for in, want := range cases {
		if got := EscapeMarkdownCell(in); got != want {
			t.Errorf("EscapeMarkdownCell(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAddFlags(t *testing.T) {
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	o := Options{Name: "cnf-test-report", ScopeLabel: "namespace"}
	supported := []string{FormatXLSX, FormatText, FormatCSV, FormatJSON, FormatMarkdown}
	AddFlags(fs, &o, supported)
	if !slices.Equal(o.Supported, supported) {
		t.Errorf("Supported %v", o.Supported)
	}

	f := fs.Lookup("format")
	// No pflag default, so cobra does not repeat it after the help text; Resolve reads "" as xlsx.
	if f == nil || f.Shorthand != "f" || f.DefValue != "" {
		t.Fatalf("format flag %+v", f)
	}
	if want := "report format: xlsx, text, csv, json or md (markdown); default xlsx"; f.Usage != want {
		t.Errorf("format usage\n got: %s\nwant: %s", f.Usage, want)
	}
	out := fs.Lookup("output")
	if out == nil || out.Shorthand != "o" || out.DefValue != "" {
		t.Fatalf("output flag %+v", out)
	}
	want := `file path for the report; its extension is set to match the report format. "-" writes the report to ` +
		`stdout (text formats only). Without it the report is written to ` +
		`cnf-test-report-<namespace>-YYYY-MM-DD_HH-MM-SS_UTC.<ext>.`
	if out.Usage != want {
		t.Errorf("output usage\n got: %s\nwant: %s", out.Usage, want)
	}

	if err := fs.Parse([]string{"-f", "md", "-o", "report"}); err != nil {
		t.Fatal(err)
	}
	if o.Format != "md" || o.Output != "report" {
		t.Errorf("parsed %q %q", o.Format, o.Output)
	}
	if got := OutputHelp("r", ""); !strings.HasSuffix(got, " r-YYYY-MM-DD_HH-MM-SS_UTC.<ext>.") {
		t.Errorf("OutputHelp without scope: %s", got)
	}
	dirFS := pflag.NewFlagSet("dir", pflag.ContinueOnError)
	AddFlags(dirFS, &Options{Name: "r", MarkdownDir: true}, supported)
	if got := dirFS.Lookup("output").Usage; !strings.HasSuffix(got, " With -f md, the path names a directory for the report files; an .md extension is dropped.") {
		t.Errorf("output usage with MarkdownDir: %s", got)
	}
	if got := FormatHelp([]string{"xlsx"}); got != "report format: xlsx; default xlsx" {
		t.Errorf("FormatHelp single: %s", got)
	}
}

func TestExitCodes(t *testing.T) {
	if ExitOK != 0 || ExitError != 1 || ExitRedirected != 3 || ExitInterrupted != 130 {
		t.Error("exit codes differ from design §7.1")
	}
}
