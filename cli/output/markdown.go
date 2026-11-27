package output

import "strings"

var markdownCellReplacer = strings.NewReplacer(
	"\r\n", "<br>",
	"\r", "<br>",
	"\n", "<br>",
	`\`, `\\`,
	"|", `\|`,
	"`", "\\`",
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
)

// EscapeMarkdownCell escapes s for a GitHub-flavoured Markdown table cell (design §4.1): backslashes, '|' and
// backticks are backslash-escaped, '&', '<' and '>' become HTML entities, and line breaks become <br>.
func EscapeMarkdownCell(s string) string {
	return markdownCellReplacer.Replace(s)
}
