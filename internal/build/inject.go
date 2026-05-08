package build

// inject.go — fallback bundle injection.
//
// The CMS ships an embedded bundle of layouts, partials, CSS, and i18n
// dictionaries (see pkg/build/fallback). InjectFallbackBundle copies them
// into the Hugo workspace so that any theme — including a third-party theme
// with no head/header/footer/list/single layouts — still produces a complete
// site.
//
// Decision rules:
//
//   - cms-* partials (head, header, footer, footer-credit, menu-name,
//     chrome-notice, social-links, social-icon) are ALWAYS injected. The
//     "cms-" prefix is reserved and never conflicts with a theme.
//
//   - Layouts (baseof, list, single, home, lang-fallback, 404) are
//     conditionally injected: only when the theme directory does NOT
//     provide an equivalent layout file. This honours theme overrides.
//
//   - cms-shell.css is ALWAYS copied to static/css/. Themes can override
//     specific rules via CSS specificity.
//
//   - i18n bundle: see InjectI18n in i18n_merge.go (PR-6).
//
// The injection runs AFTER ExportToHugo writes content/ and config.yaml,
// and BEFORE the Hugo plugin runs `hugo build`.
//
// See docs/theme-fallback-architecture.md §5.

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"cms/pkg/build/fallback"
)

// InjectOptions controls the fallback bundle injection.
type InjectOptions struct {
	// WorkDir is the Hugo workspace root (the directory containing
	// content/, config.yaml, etc.). Layouts/partials/static/i18n/ will be
	// created under it as needed.
	WorkDir string

	// ThemeDir is the absolute path to the active theme. May be empty when
	// the tenant has no theme configured — in that case all CMS fallback
	// layouts are injected (theme-less site uses CMS chrome entirely).
	ThemeDir string

	// Log is an optional logger for diagnostics (e.g. which layouts were
	// skipped because the theme provided one).
	Log func(format string, args ...any)
}

// InjectionReport summarises what happened during injection. Useful for
// build diagnostics (BuildJob.DiagnosticsJSON).
type InjectionReport struct {
	LayoutsInjected []string `json:"layouts_injected"`
	LayoutsSkipped  []string `json:"layouts_skipped"`
	PartialsCopied  int      `json:"partials_copied"`
	StaticCopied    int      `json:"static_copied"`
}

// InjectFallbackBundle writes CMS fallback layouts/partials/CSS into
// opts.WorkDir, skipping any layout the theme already provides.
//
// Idempotent: re-running it on the same workdir overwrites only the files
// it owns (cms-* partials and cms-shell.css always; conditional layouts
// only when the theme still doesn't provide them).
func InjectFallbackBundle(opts InjectOptions) (*InjectionReport, error) {
	if opts.WorkDir == "" {
		return nil, fmt.Errorf("inject: WorkDir is required")
	}
	rep := &InjectionReport{}
	logf := opts.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}

	// Snapshot theme layout filenames once so the per-kind probe is O(1).
	themeLayouts := scanThemeLayouts(opts.ThemeDir)

	// 1) Conditional layouts.
	for _, lf := range fallback.LayoutFiles {
		dst := filepath.Join(opts.WorkDir, "layouts", lf.Path)
		if themeProvidesLayout(themeLayouts, lf.Kind) {
			rep.LayoutsSkipped = append(rep.LayoutsSkipped, lf.Path)
			logf("[inject] skip %s (theme provides equivalent for kind=%s)", lf.Path, lf.Kind)
			continue
		}
		if err := copyEmbeddedFile(fallback.FS, "layouts/"+lf.Path, dst); err != nil {
			return rep, fmt.Errorf("inject: copy layout %s: %w", lf.Path, err)
		}
		rep.LayoutsInjected = append(rep.LayoutsInjected, lf.Path)
		logf("[inject] write layouts/%s", lf.Path)
	}

	// 2) Always-on cms-* partials.
	for _, p := range fallback.PartialFiles {
		dst := filepath.Join(opts.WorkDir, "layouts", "partials", p)
		if err := copyEmbeddedFile(fallback.FS, "layouts/partials/"+p, dst); err != nil {
			return rep, fmt.Errorf("inject: copy partial %s: %w", p, err)
		}
		rep.PartialsCopied++
	}

	// 2.5) Always-on shortcodes — injected only when the theme does NOT
	// provide one with the same name, so theme overrides are respected.
	for _, sc := range fallback.ShortcodeFiles {
		dst := filepath.Join(opts.WorkDir, "layouts", "shortcodes", sc)
		// Skip if theme already has this shortcode.
		themeSC := filepath.Join(opts.ThemeDir, "layouts", "shortcodes", sc)
		if _, err := os.Stat(themeSC); err == nil {
			logf("[inject] skip shortcode %s (theme provides it)", sc)
			continue
		}
		if err := copyEmbeddedFile(fallback.FS, "layouts/shortcodes/"+sc, dst); err != nil {
			return rep, fmt.Errorf("inject: copy shortcode %s: %w", sc, err)
		}
		logf("[inject] write layouts/shortcodes/%s", sc)
	}

	// 3) Always-on static assets (currently only cms-shell.css).
	staticFS, err := fallback.Static()
	if err != nil {
		return rep, fmt.Errorf("inject: open static FS: %w", err)
	}
	if err := fs.WalkDir(staticFS, ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		dst := filepath.Join(opts.WorkDir, "static", path)
		f, err := staticFS.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return writeReaderTo(dst, f)
	}); err != nil {
		return rep, fmt.Errorf("inject: copy static: %w", err)
	}
	rep.StaticCopied = countStatic(staticFS)

	logf("[inject] done: %d layouts injected, %d skipped, %d partials, %d static",
		len(rep.LayoutsInjected), len(rep.LayoutsSkipped), rep.PartialsCopied, rep.StaticCopied)
	return rep, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Theme capability detection
// ─────────────────────────────────────────────────────────────────────────────

// scanThemeLayouts returns the set of layout file paths (relative to
// themeDir/layouts) the theme ships, e.g. {"_default/list.html",
// "_default/baseof.html", "partials/header.html", ...}.
//
// Returns an empty map when themeDir is missing or unreadable — caller will
// then inject every fallback layout.
func scanThemeLayouts(themeDir string) map[string]bool {
	out := map[string]bool{}
	if themeDir == "" {
		return out
	}
	root := filepath.Join(themeDir, "layouts")
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return out
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		out[filepath.ToSlash(rel)] = true
		return nil
	})
	return out
}

// themeProvidesLayout reports whether the theme already ships a layout that
// would be picked by Hugo's lookup chain for the given kind. We accept
// several common naming patterns to cover non-standard themes.
func themeProvidesLayout(themeLayouts map[string]bool, kind fallback.LayoutKind) bool {
	switch kind {
	case fallback.LayoutKindBaseof:
		return themeLayouts["_default/baseof.html"]

	case fallback.LayoutKindList:
		return themeLayouts["_default/list.html"] ||
			themeLayouts["_default/section.html"]

	case fallback.LayoutKindSingle:
		return themeLayouts["_default/single.html"] ||
			themeLayouts["page/single.html"] ||
			themeLayouts["post/single.html"] ||
			themeLayouts["posts/single.html"] ||
			themeLayouts["article/single.html"] ||
			themeLayouts["articles/single.html"]

	case fallback.LayoutKindHome:
		return themeLayouts["index.html"] ||
			themeLayouts["_default/home.html"] ||
			themeLayouts["_default/index.html"]

	case fallback.LayoutKindLangFallback:
		// Theme cannot conflict — this is a CMS-only layout name.
		return false

	case fallback.LayoutKind404:
		return themeLayouts["404.html"]
	}
	return false
}

// ─────────────────────────────────────────────────────────────────────────────
// File helpers
// ─────────────────────────────────────────────────────────────────────────────

func copyEmbeddedFile(efs fs.FS, srcPath, dstPath string) error {
	src, err := efs.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open embed %s: %w", srcPath, err)
	}
	defer src.Close()
	return writeReaderTo(dstPath, src)
}

func writeReaderTo(dstPath string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, r); err != nil {
		return err
	}
	return nil
}

func countStatic(staticFS fs.FS) int {
	n := 0
	_ = fs.WalkDir(staticFS, ".", func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}
