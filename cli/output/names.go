package output

import (
	"strings"
	"time"
	"unicode"
)

// TimestampLayout is the Go layout of the timestamp in default file names; [Timestamp] adds the "_UTC" suffix.
const TimestampLayout = "2006-01-02_15-04-05"

// Timestamp returns now in UTC in the default file name layout, such as "2026-11-27_14-05-09_UTC".
func Timestamp(now time.Time) string {
	return now.UTC().Format(TimestampLayout) + "_UTC"
}

// DefaultName returns the default report file name <prefix>[-<scope>]-<timestamp>_UTC<ext> (design §3.3). The
// scope (a namespace, host or chart) is left out when empty; characters other than letters, digits, '.', '_' and
// '-' in it are replaced with '_', so it can't add a directory. ext may be given with or without the leading dot.
func DefaultName(prefix, scope, ext string, now time.Time) string {
	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return defaultStem(prefix, scope, now) + ext
}

func defaultStem(prefix, scope string, now time.Time) string {
	if scope = sanitizeScope(scope); scope != "" {
		return prefix + "-" + scope + "-" + Timestamp(now)
	}
	return prefix + "-" + Timestamp(now)
}

func sanitizeScope(scope string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, strings.TrimSpace(scope))
}

// DisplayTime formats t for text, md and xlsx reports: "2026-11-27 14:05:09 UTC" (design §3.6).
func DisplayTime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05") + " UTC"
}

// MachineTime formats t for json, csv and llm reports: RFC 3339 in UTC, "2026-11-27T14:05:09Z" (design §3.6).
func MachineTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
