package utils

import (
	"regexp"
	"strings"
)

var (
	wrappedBoldTableLineRE          = regexp.MustCompile(`\*\*\s*\|`)
	wrappedBoldTableLineEndRE       = regexp.MustCompile(`\|\s*\*\*`)
	wrappedUnderscoreTableLineRE    = regexp.MustCompile(`__\s*\|`)
	wrappedUnderscoreTableLineEndRE = regexp.MustCompile(`\|\s*__`)
)

// NormalizeWrappedTableLines fixes malformed markdown table rows that were
// accidentally wrapped as a whole in bold markers, e.g.:
//
//	**| 列1 | 列2 |**
//
// It preserves the table row itself while removing the invalid outer wrapper.
func NormalizeWrappedTableLines(source string) string {
	lines := strings.Split(source, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "**|") && strings.HasSuffix(trimmed, "|**"):
			updated := wrappedBoldTableLineRE.ReplaceAllString(line, "|")
			updated = wrappedBoldTableLineEndRE.ReplaceAllString(updated, "|")
			out = append(out, updated)
		case strings.HasPrefix(trimmed, "__|") && strings.HasSuffix(trimmed, "|__"):
			updated := wrappedUnderscoreTableLineRE.ReplaceAllString(line, "|")
			updated = wrappedUnderscoreTableLineEndRE.ReplaceAllString(updated, "|")
			out = append(out, updated)
		default:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
