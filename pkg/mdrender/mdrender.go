// Package mdrender is the single source of truth for the platform's Markdown→HTML
// rendering configuration (yuin/goldmark: GFM + Footnote + auto heading IDs + raw HTML).
//
// Both the Go SSG build pipeline (internal/render) and the creator instant-preview
// endpoint use this exact config, so the editor's draft preview matches the published
// Go-engine output character-for-character. Hugo-only constructs (shortcodes, render
// hooks, theme templates/CSS) are deliberately NOT processed here — they pass through
// as literal source / raw HTML, which is the intended preview behavior.
package mdrender

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// New builds a goldmark.Markdown with the platform's canonical options. Keep this in
// lockstep with what the SSG/Hugo Go-engine path expects.
func New() goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,      // tables, strikethrough, autolinks, task lists
			extension.Footnote, // footnotes
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			gmhtml.WithUnsafe(), // allow raw HTML (shortcodes/HTML pass through as source)
		),
	)
}

// shared is a process-wide instance. goldmark.Markdown is safe for concurrent Convert.
var shared = New()

// ToHTML renders markdown to HTML using the canonical config.
func ToHTML(raw string) (string, error) {
	var buf bytes.Buffer
	if err := shared.Convert([]byte(raw), &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// ToHTMLWithPlatformShortcodes expands the small set of platform-authored
// shortcodes that also need to work in API previews, then renders Markdown.
func ToHTMLWithPlatformShortcodes(raw string) (string, error) {
	return ToHTML(ExpandPlatformShortcodes(raw))
}
