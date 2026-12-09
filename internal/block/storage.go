package block

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// AccessTag represents a parsed access control tag from markdown.
type AccessTag struct {
	Type string `json:"type"`           // "free" | "paid" | "paid_once"
	Tier string `json:"tier,omitempty"` // subscription tier name, e.g. "gold", "silver"
	TTL  string `json:"ttl,omitempty"`  // minimum remaining subscription time, e.g. "30d", "90d"
}

// ContentSection represents a parsed section of markdown with its access level.
type ContentSection struct {
	Content string    `json:"content"` // raw markdown text
	Access  AccessTag `json:"access"`
}

// ParsedMarkdown is the result of parsing a markdown file with access tags.
type ParsedMarkdown struct {
	Sections []ContentSection `json:"sections"`
}

// UserAccessInfo describes what a user is allowed to see.
type UserAccessInfo struct {
	IsLoggedIn    bool
	HasRecurring  bool   // has active recurring subscription
	HasOneTime    bool   // has active one-time subscription
	Tier          string // user's subscription tier
	RemainingDays int    // days until subscription expires
}

// tierRank maps tier names to numeric ranks for comparison.
var tierRank = map[string]int{
	"":         0,
	"bronze":   1,
	"silver":   2,
	"gold":     3,
	"platinum": 4,
}

// ReadMarkdownFile reads raw markdown content from disk.
func ReadMarkdownFile(basePath, filePath string) (string, error) {
	full := filepath.Join(basePath, filePath)
	if !pathUnder(basePath, full) {
		return "", fmt.Errorf("invalid markdown path")
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", fmt.Errorf("read markdown file: %w", err)
	}
	return string(data), nil
}

// WriteMarkdownFile writes raw markdown content to disk.
func WriteMarkdownFile(basePath, filePath string, content string) error {
	full := filepath.Join(basePath, filePath)
	if !pathUnder(basePath, full) {
		return fmt.Errorf("invalid markdown path")
	}
	dir := filepath.Dir(full)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create markdown file directory: %w", err)
	}
	if err := os.WriteFile(full, []byte(content), 0644); err != nil {
		return fmt.Errorf("write markdown file: %w", err)
	}
	return nil
}

// GenerateMarkdownFilePath produces a deterministic storage path for a content's
// markdown file based on its UUID and version number.
func GenerateMarkdownFilePath(contentUUID string, version uint) string {
	return filepath.Join("markdown", contentUUID, fmt.Sprintf("v%d.md", version))
}

// openTagRe matches opening access tags like <!-- paid -->, <!-- paid_once -->,
// <!-- paid ttl=30d -->, <!-- paid tier=gold -->, <!-- paid tier=silver ttl=90d -->.
var openTagRe = regexp.MustCompile(`<!--\s*(paid(?:_once)?)((?:\s+\w+=\S+)*)\s*-->`)

// closeTagRe matches closing tags <!-- /paid --> or <!-- /paid_once -->.
var closeTagRe = regexp.MustCompile(`<!--\s*/(paid(?:_once)?)\s*-->`)

// attrRe matches key=value pairs inside an opening tag.
var attrRe = regexp.MustCompile(`(\w+)=(\S+)`)

// tagMatch holds position and metadata for a single access control tag found in markdown.
type tagMatch struct {
	start    int
	end      int
	tagType  string
	tier     string
	ttl      string
	isClose  bool
	closeFor string
}

// ParseAccessTags parses markdown into sections split by access control tags.
func ParseAccessTags(markdown string) *ParsedMarkdown {

	// Collect all open and close tag positions.
	var matches []tagMatch

	for _, loc := range openTagRe.FindAllStringSubmatchIndex(markdown, -1) {
		fullStart, fullEnd := loc[0], loc[1]
		tagType := markdown[loc[2]:loc[3]]
		attrStr := ""
		if loc[4] != -1 {
			attrStr = markdown[loc[4]:loc[5]]
		}

		tier := ""
		ttl := ""
		for _, a := range attrRe.FindAllStringSubmatch(attrStr, -1) {
			switch a[1] {
			case "tier":
				tier = a[2]
			case "ttl":
				ttl = a[2]
			}
		}

		matches = append(matches, tagMatch{
			start:   fullStart,
			end:     fullEnd,
			tagType: tagType,
			tier:    tier,
			ttl:     ttl,
		})
	}

	for _, loc := range closeTagRe.FindAllStringSubmatchIndex(markdown, -1) {
		fullStart, fullEnd := loc[0], loc[1]
		closeFor := markdown[loc[2]:loc[3]]
		matches = append(matches, tagMatch{
			start:    fullStart,
			end:      fullEnd,
			isClose:  true,
			closeFor: closeFor,
		})
	}

	// Sort by start position.
	sortMatches(matches)

	result := &ParsedMarkdown{}
	cursor := 0

	for len(matches) > 0 {
		m := matches[0]

		if m.isClose {
			// Stray close tag — treat text before it as free, skip the tag.
			if cursor < m.start {
				addFreeSection(result, markdown[cursor:m.start])
			}
			cursor = m.end
			matches = matches[1:]
			continue
		}

		// Add any free content before this open tag.
		if cursor < m.start {
			addFreeSection(result, markdown[cursor:m.start])
		}

		// Find the matching close tag.
		openTag := m
		matches = matches[1:]
		cursor = openTag.end

		closeIdx := -1
		for i, cm := range matches {
			if cm.isClose && cm.closeFor == openTag.tagType {
				closeIdx = i
				break
			}
		}

		if closeIdx >= 0 {
			closeMatch := matches[closeIdx]
			sectionContent := markdown[openTag.end:closeMatch.start]
			result.Sections = append(result.Sections, ContentSection{
				Content: sectionContent,
				Access: AccessTag{
					Type: openTag.tagType,
					Tier: openTag.tier,
					TTL:  openTag.ttl,
				},
			})
			cursor = closeMatch.end
			// Remove the close tag and everything before it from matches.
			matches = matches[closeIdx+1:]
		} else {
			// No close tag found — treat the rest as gated content.
			sectionContent := markdown[openTag.end:]
			result.Sections = append(result.Sections, ContentSection{
				Content: sectionContent,
				Access: AccessTag{
					Type: openTag.tagType,
					Tier: openTag.tier,
					TTL:  openTag.ttl,
				},
			})
			cursor = len(markdown)
			matches = nil
		}
	}

	// Remaining text after last tag.
	if cursor < len(markdown) {
		addFreeSection(result, markdown[cursor:])
	}

	return result
}

func addFreeSection(pm *ParsedMarkdown, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	pm.Sections = append(pm.Sections, ContentSection{
		Content: text,
		Access:  AccessTag{Type: "free"},
	})
}

// sortMatches performs a simple insertion sort on tag matches by start position.
func sortMatches(matches []tagMatch) {
	for i := 1; i < len(matches); i++ {
		key := matches[i]
		j := i - 1
		for j >= 0 && matches[j].start > key.start {
			matches[j+1] = matches[j]
			j--
		}
		matches[j+1] = key
	}
}

// FilterByAccess returns only the markdown sections the user can see.
// Gated sections the user cannot access are replaced with a placeholder comment.
func FilterByAccess(parsed *ParsedMarkdown, userAccess *UserAccessInfo) string {
	if parsed == nil {
		return ""
	}

	var buf strings.Builder
	placeholder := "<!-- 此内容需要订阅后查看 -->\n"

	for _, sec := range parsed.Sections {
		if canAccess(sec.Access, userAccess) {
			buf.WriteString(sec.Content)
		} else {
			buf.WriteString(placeholder)
		}
	}
	return buf.String()
}

// canAccess determines whether a user can view a section with the given access tag.
func canAccess(tag AccessTag, user *UserAccessInfo) bool {
	switch tag.Type {
	case "free", "":
		return true
	case "paid":
		if !user.IsLoggedIn || !user.HasRecurring {
			return false
		}
	case "paid_once":
		if !user.IsLoggedIn || !user.HasOneTime {
			return false
		}
	default:
		return false
	}

	// Check tier requirement.
	if tag.Tier != "" {
		requiredRank, ok := tierRank[strings.ToLower(tag.Tier)]
		if !ok {
			requiredRank = 0
		}
		userRank, ok := tierRank[strings.ToLower(user.Tier)]
		if !ok {
			userRank = 0
		}
		if userRank < requiredRank {
			return false
		}
	}

	// Check TTL requirement.
	if tag.TTL != "" {
		requiredDays := parseTTLDays(tag.TTL)
		if user.RemainingDays < requiredDays {
			return false
		}
	}

	return true
}

// parseTTLDays parses a TTL string like "30d" or "90d" into days.
func parseTTLDays(ttl string) int {
	ttl = strings.TrimSpace(strings.ToLower(ttl))
	if strings.HasSuffix(ttl, "d") {
		n, err := strconv.Atoi(strings.TrimSuffix(ttl, "d"))
		if err != nil {
			return 0
		}
		return n
	}
	return 0
}

// pathUnder reports whether target resolves inside base.
func pathUnder(base, target string) bool {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
