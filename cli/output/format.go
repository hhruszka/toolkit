package output

import (
	"slices"
	"strings"
)

// Canonical format names.
const (
	FormatXLSX     = "xlsx"
	FormatText     = "text"
	FormatJSON     = "json"
	FormatMarkdown = "md"
	FormatCSV      = "csv"
	FormatLLM      = "llm"
)

// Format describes one report format of the shared registry.
type Format struct {
	// Name is the canonical name, such as "md".
	Name string
	// Aliases are the other names accepted by -f, such as "markdown".
	Aliases []string
	// Extensions are the accepted file extensions, with the leading dot; the first one is written.
	Extensions []string

	text bool
}

// Text reports whether the format is a text format, which can be written to stdout with -o -.
func (f Format) Text() bool { return f.text }

// Ext returns the extension written for the format, such as ".md".
func (f Format) Ext() string { return f.Extensions[0] }

// accepts reports whether ext (with the leading dot, any case) is one of the format's extensions.
func (f Format) accepts(ext string) bool {
	return slices.Contains(f.Extensions, strings.ToLower(ext))
}

// matches reports whether name (already normalised) is the canonical name or an alias.
func (f Format) matches(name string) bool {
	return name == f.Name || slices.Contains(f.Aliases, name)
}

// registry is the shared format table, in the order of the design (§3.1).
var registry = []Format{
	{Name: FormatXLSX, Aliases: []string{"xls"}, Extensions: []string{".xlsx"}},
	{Name: FormatText, Aliases: []string{"txt"}, Extensions: []string{".txt", ".text"}, text: true},
	{Name: FormatJSON, Extensions: []string{".json"}, text: true},
	{Name: FormatMarkdown, Aliases: []string{"markdown"}, Extensions: []string{".md", ".markdown"}, text: true},
	{Name: FormatCSV, Extensions: []string{".csv"}, text: true},
	{Name: FormatLLM, Extensions: []string{".json"}, text: true},
}

// Formats returns a copy of the format registry.
func Formats() []Format {
	out := make([]Format, len(registry))
	for i, f := range registry {
		f.Aliases = slices.Clone(f.Aliases)
		f.Extensions = slices.Clone(f.Extensions)
		out[i] = f
	}
	return out
}

// Lookup finds a format by canonical name or alias. The name is case-insensitive and surrounding whitespace is
// ignored.
func Lookup(name string) (Format, bool) {
	name = normalize(name)
	for _, f := range registry {
		if f.matches(name) {
			return f, true
		}
	}
	return Format{}, false
}

func normalize(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
