package output

import (
	"io"
	"os"
	"strings"

	"github.com/spf13/pflag"
)

// Options holds the values of the -f and -o flags and the settings of the command that owns them.
type Options struct {
	// Format is the value of -f; empty means xlsx.
	Format string
	// Output is the value of -o: a file path, "-" for stdout, or empty for the default name.
	Output string

	// Supported lists the canonical formats the command supports. [AddFlags] sets it.
	Supported []string
	// Name is the report name used in the default file name, such as "cnf-test-report". Required.
	Name string
	// ScopeLabel names the scope in the -o help text, such as "namespace" or "host"; empty when the command
	// has no scope.
	ScopeLabel string
	// MarkdownParts, when set, splits the md report into one file per slug: <stem>_N-of-M-<slug>.md (§4.3).
	MarkdownParts []string
	// MarkdownDir, when true, writes the md report as a directory of files (§4.4): -o (without an .md or
	// .markdown extension) or the default name without extension names the directory, which must not exist yet.
	// Use it when the files are only known after the run; write the report with [Target.WriteDir]. It cannot be
	// combined with MarkdownParts.
	MarkdownDir bool
	// FileMode is the permission of every report file written; zero means 0644. Tools whose reports can contain
	// secrets use 0600 (workspace decision-3). Directories created for a [Options.MarkdownDir] report get the
	// same permission plus search (x) wherever read is granted, so 0600 gives 0700.
	FileMode os.FileMode

	// Stdout receives the report with -o -; nil means os.Stdout.
	Stdout io.Writer
	// Stderr receives warnings and "Report saved: <path>"; nil means os.Stderr.
	Stderr io.Writer
}

// AddFlags registers -f/--format (default xlsx) and -o/--output with the standard help texts on fs, typically
// cmd.Flags() or cmd.PersistentFlags() of a cobra command, and records supported in o.Supported. Set o.Name and
// o.ScopeLabel before calling it, since the -o help text names the default file.
//
// -f is registered without a default value, so the help shows the default once, in the standard help text;
// [Resolve] treats an empty -f as xlsx. With [Options.MarkdownDir] set, the -o help adds that the md report is a
// directory.
func AddFlags(fs *pflag.FlagSet, o *Options, supported []string) {
	o.Supported = supported
	fs.StringVarP(&o.Format, "format", "f", "", FormatHelp(supported))
	help := OutputHelp(o.Name, o.ScopeLabel)
	if o.MarkdownDir {
		help += ` With -f md, the path names a directory for the report files; an .md extension is dropped.`
	}
	fs.StringVarP(&o.Output, "output", "o", "", help)
}

// FormatHelp returns the -f help text, such as "report format: xlsx, text, csv, json or md (markdown); default xlsx".
func FormatHelp(supported []string) string {
	names := make([]string, 0, len(supported))
	for _, s := range supported {
		name := normalize(s)
		if f, ok := Lookup(name); ok {
			name = f.Name
		}
		if name == FormatMarkdown {
			name = "md (markdown)"
		}
		names = append(names, name)
	}
	return "report format: " + joinOr(names) + "; default " + FormatXLSX
}

// OutputHelp returns the -o help text for a report called name with the given scope label (may be empty).
func OutputHelp(name, scopeLabel string) string {
	if name == "" {
		name = "<report-name>"
	}
	pattern := name
	if scopeLabel != "" {
		pattern += "-<" + scopeLabel + ">"
	}
	pattern += "-YYYY-MM-DD_HH-MM-SS_UTC.<ext>"
	return `file path for the report; its extension is set to match the report format. "-" writes the report to ` +
		`stdout (text formats only). Without it the report is written to ` + pattern + `.`
}

func joinOr(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}
