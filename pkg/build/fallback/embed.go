// Package fallback embeds the CMS fallback bundle (layouts, partials, css,
// i18n) used by the build pipeline to keep tenant sites renderable regardless
// of theme completeness.
//
// Architecture: docs/theme-fallback-architecture.md
//
// Bundle layout:
//
//	layouts/
//	  _default/
//	    baseof.html         universal shell with 4-tier degradation
//	    list.html           section / taxonomy / term
//	    single.html
//	    lang-fallback.html  multi-language stub landing
//	  index.html            homepage when theme has none
//	  404.html
//	  partials/
//	    cms-head.html
//	    cms-header.html
//	    cms-footer.html
//	    cms-footer-credit.html
//	    cms-menu-name.html
//	    cms-chrome-notice.html
//	    cms-social-links.html
//	    cms-social-icon.html
//	static/
//	  css/cms-shell.css
//	i18n/
//	  zh.toml
//	  en.toml
//
// Layouts are conditionally injected (only when theme lacks them); partials
// are always injected (cms- prefix prevents collision); CSS and i18n are
// merged into the workdir before Hugo runs.
//
// See pkg/build/fallback/inject for the injection logic.
package fallback

import (
	"embed"
	"io/fs"
)

// FS holds the entire fallback bundle. Consumers should use the Sub-FS
// helpers (Layouts, Static, I18n) rather than FS directly so that bundle
// reorganisations are localised.
//
//go:embed layouts/_default/baseof.html
//go:embed layouts/_default/list.html
//go:embed layouts/_default/single.html
//go:embed layouts/_default/lang-fallback.html
//go:embed layouts/index.html
//go:embed layouts/404.html
//go:embed layouts/partials/cms-head.html
//go:embed layouts/partials/cms-header.html
//go:embed layouts/partials/cms-footer.html
//go:embed layouts/partials/cms-footer-credit.html
//go:embed layouts/partials/cms-menu-name.html
//go:embed layouts/partials/cms-chrome-notice.html
//go:embed layouts/partials/cms-social-links.html
//go:embed layouts/partials/cms-social-icon.html
//go:embed layouts/shortcodes/video.html
//go:embed layouts/shortcodes/gallery.html
//go:embed static/css/cms-shell.css
//go:embed i18n/zh.toml
//go:embed i18n/en.toml
var FS embed.FS

// Layouts returns the layouts/ subtree.
func Layouts() (fs.FS, error) {
	return fs.Sub(FS, "layouts")
}

// Static returns the static/ subtree (CSS, eventually JS / images).
func Static() (fs.FS, error) {
	return fs.Sub(FS, "static")
}

// I18n returns the i18n/ subtree (TOML dictionaries per language).
func I18n() (fs.FS, error) {
	return fs.Sub(FS, "i18n")
}

// LayoutKind identifies a Hugo layout the bundle ships, used by injection
// logic to decide whether the theme already provides an equivalent.
type LayoutKind string

const (
	LayoutKindBaseof       LayoutKind = "baseof"
	LayoutKindList         LayoutKind = "list"
	LayoutKindSingle       LayoutKind = "single"
	LayoutKindHome         LayoutKind = "home"
	LayoutKindLangFallback LayoutKind = "lang_fallback"
	LayoutKind404          LayoutKind = "404"
)

// LayoutFile describes one layout entry in the bundle.
type LayoutFile struct {
	Kind LayoutKind
	// Path within the embedded FS (under "layouts/").
	Path string
}

// Layouts the bundle ships, in injection order. baseof must be first so it is
// in place before per-kind layouts that reference its blocks.
var LayoutFiles = []LayoutFile{
	{Kind: LayoutKindBaseof, Path: "_default/baseof.html"},
	{Kind: LayoutKindList, Path: "_default/list.html"},
	{Kind: LayoutKindSingle, Path: "_default/single.html"},
	{Kind: LayoutKindLangFallback, Path: "_default/lang-fallback.html"},
	{Kind: LayoutKindHome, Path: "index.html"},
	{Kind: LayoutKind404, Path: "404.html"},
}

// PartialFiles lists every cms-* partial. They are always injected (cms-
// prefix is reserved and never clashes with a theme).
var PartialFiles = []string{
	"cms-head.html",
	"cms-header.html",
	"cms-footer.html",
	"cms-footer-credit.html",
	"cms-menu-name.html",
	"cms-chrome-notice.html",
	"cms-social-links.html",
	"cms-social-icon.html",
}

// ShortcodeFiles lists fallback shortcodes. Injected only when the theme
// does not provide its own version (same name takes precedence).
var ShortcodeFiles = []string{
	"video.html",
	"gallery.html",
}

// SupportedI18nLangs are the language codes for which a fallback dictionary
// exists. P0 ships zh + en; P1 will add ja/ko/es/fr/de/ru.
var SupportedI18nLangs = []string{"zh", "en"}
