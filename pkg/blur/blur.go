// Package blur provides build-time content obfuscation for paid content.
//
// It replaces text characters and images in HTML with opaque placeholders
// so that the blur version's source code contains no recoverable original content.
package blur

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Config controls blur behavior.
type Config struct {
	// PreviewChars is the number of leading plain-text characters to keep
	// visible as a free preview before obfuscation starts. Default 200.
	PreviewChars int

	// PlaceholderImage is the src used to replace <img> in paid blocks.
	// Example: "/assets/blur-placeholder.svg"
	PlaceholderImage string
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		PreviewChars:     200,
		PlaceholderImage: "/assets/blur-placeholder.svg",
	}
}

// HTML applies the full blur pipeline to an HTML fragment:
//  1. Replace <img> tags in the fragment with placeholder images.
//  2. Replace visible text characters with obfuscation glyphs.
//
// The first cfg.PreviewChars visible characters are kept as-is.
func HTML(html string, cfg Config) string {
	// PreviewChars == 0 means "blur everything" (used for paid blocks where the
	// free preview is the content before the marker, not the first N chars).
	// Only apply the default when the caller hasn't set it at all (< 0 guard
	// removed — Config is a value type, zero-value means "no preview").
	if cfg.PreviewChars < 0 {
		cfg.PreviewChars = 200
	}
	if cfg.PlaceholderImage == "" {
		cfg.PlaceholderImage = "/assets/blur-placeholder.svg"
	}

	html = Images(html, cfg)
	html = Text(html, cfg)
	return html
}

// ---------------------------------------------------------------------------
// Image blur
// ---------------------------------------------------------------------------

// imgRe matches <img ...> tags (self-closing or not).
var imgRe = regexp.MustCompile(`(?i)<img\b([^>]*)\/?>`)

// srcRe extracts the src attribute value.
var srcRe = regexp.MustCompile(`(?i)\bsrc\s*=\s*"([^"]*)"`)

// widthRe extracts width attribute.
var widthRe = regexp.MustCompile(`(?i)\bwidth\s*=\s*"([^"]*)"`)

// heightRe extracts height attribute.
var heightRe = regexp.MustCompile(`(?i)\bheight\s*=\s*"([^"]*)"`)

// altRe extracts alt attribute value.
var altRe = regexp.MustCompile(`(?i)\balt\s*=\s*"([^"]*)"`)

// Images replaces all <img> tags with a blurred placeholder.
//
// Original src is removed entirely — the output HTML contains no reference
// to the original image URL.
func Images(html string, cfg Config) string {
	return imgRe.ReplaceAllStringFunc(html, func(tag string) string {
		alt := ""
		if m := altRe.FindStringSubmatch(tag); len(m) > 1 {
			alt = m[1]
		}
		w := ""
		if m := widthRe.FindStringSubmatch(tag); len(m) > 1 {
			w = m[1]
		}
		h := ""
		if m := heightRe.FindStringSubmatch(tag); len(m) > 1 {
			h = m[1]
		}
		attrs := fmt.Sprintf(`src="%s" alt="%s" class="cms-paid-blur"`, cfg.PlaceholderImage, alt)
		if w != "" {
			attrs += fmt.Sprintf(` data-original-width="%s"`, w)
		}
		if h != "" {
			attrs += fmt.Sprintf(` data-original-height="%s"`, h)
		}
		return "<img " + attrs + " />"
	})
}

// ---------------------------------------------------------------------------
// Text blur
// ---------------------------------------------------------------------------

// Text replaces visible text characters inside HTML with obfuscation glyphs.
//
// Rules:
//   - HTML tags are preserved verbatim (structure stays intact).
//   - The first cfg.PreviewChars visible characters are kept as-is.
//   - After the preview: CJK characters → '█', letters/digits → '•'.
//   - Whitespace, punctuation, and line breaks are preserved (visual rhythm).
func Text(html string, cfg Config) string {
	var b strings.Builder
	b.Grow(len(html))

	visibleSeen := 0
	inTag := false

	for _, r := range html {
		if r == '<' {
			inTag = true
			b.WriteRune(r)
			continue
		}
		if r == '>' && inTag {
			inTag = false
			b.WriteRune(r)
			continue
		}
		if inTag {
			b.WriteRune(r)
			continue
		}

		// Outside a tag — visible text
		if unicode.IsSpace(r) || isPunctuation(r) {
			// Preserve whitespace and punctuation always
			b.WriteRune(r)
			continue
		}

		visibleSeen++
		if visibleSeen <= cfg.PreviewChars {
			b.WriteRune(r) // preview zone — keep original
			continue
		}

		// Obfuscate
		if isCJK(r) {
			b.WriteRune('█')
		} else {
			b.WriteRune('•')
		}
	}

	return b.String()
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hangul, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r)
}

func isPunctuation(r rune) bool {
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}
