package build

// theme_compat.go — automatic Hugo theme template compatibility patches.
//
// Many Hugo themes use APIs that vary across Hugo versions. When a tenant
// installs a third-party theme, the build may fail with cryptic template
// errors like "can't evaluate field IsServer in type page.Site".
//
// This module scans theme template files BEFORE Hugo runs and applies
// safe, deterministic text replacements for known incompatibilities.
// Each patch is a regex substitution with a clear rationale.
//
// The scanner runs on the workspace copy of the theme (under
// <workspace>/themes/<name>/) so the original theme directory is never
// modified.
//
// Architecture:
//   1. PatchThemeCompat is called from framework.go after fallback injection
//      but before Hugo build.
//   2. It walks all .html files under the theme layouts directory.
//   3. For each file, it applies all known patches in order.
//   4. If any patch fires, the file is rewritten in place.
//   5. A report of all patches applied is returned for build diagnostics.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ThemeCompatPatch defines a single compatibility patch.
type ThemeCompatPatch struct {
	// ID is a short identifier for diagnostics, e.g. "site-isserver".
	ID string
	// Description explains what the patch does.
	Description string
	// Source records where this compatibility rule came from.
	Source string
	// Risk is "low", "medium", or "high". Only low/medium rules are applied
	// automatically; high-risk migrations should be surfaced to operators.
	Risk string
	// Pattern matches the incompatible template code.
	Pattern *regexp.Regexp
	// Replacement is the Go template code that replaces the match.
	// May use $1, $2 etc. for capture groups.
	Replacement string
	// ErrorPattern matches Hugo output that points to this incompatibility.
	ErrorPattern *regexp.Regexp
}

// ThemeCompatReport summarises patches applied during a build.
type ThemeCompatReport struct {
	// PatchesApplied lists every individual patch application.
	PatchesApplied []ThemeCompatPatchEntry `json:"patches_applied,omitempty"`
	// FilesScanned is the total number of .html files examined.
	FilesScanned int `json:"files_scanned"`
	// FilesPatched is the number of files that were modified.
	FilesPatched int `json:"files_patched"`
}

// ThemeCompatPatchEntry records one patch application.
type ThemeCompatPatchEntry struct {
	File    string `json:"file"`
	PatchID string `json:"patch_id"`
	Desc    string `json:"description"`
}

// knownPatches is the ordered list of compatibility patches.
// Add new patches here as we discover more theme incompatibilities.
var knownPatches = []ThemeCompatPatch{
	{
		// .Site.IsServer — not available in all Hugo builds/versions.
		// Safe replacement: false (we never run in server mode for SSG).
		ID:          "site-isserver",
		Description: "Replace .Site.IsServer with false (not available in SSG builds)",
		Source:      "Hugo template runtime: server-only flag unavailable in static builds",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\.\s*Site\s*\.\s*IsServer\b`),
		Replacement: "false",
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field IsServer|\.Site\.IsServer)`,
		),
	},
	{
		// hugo.IsServer — same issue, function-style variant.
		ID:          "hugo-isserver",
		Description: "Replace hugo.IsServer with false",
		Source:      "Hugo template runtime: static builds never run in server mode",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\bhugo\s*\.\s*IsServer\b`),
		Replacement: "false",
	},
	{
		// .Hugo.Generator — deprecated in Hugo 0.120+, replaced by hugo.Generator.
		// The old .Hugo global was removed; templates referencing it fail.
		ID:          "hugo-generator-dot",
		Description: "Replace .Hugo.Generator with hugo.Generator",
		Source:      "Hugo 0.120+ migration: .Hugo namespace moved to hugo template package",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\.\s*Hugo\s*\.\s*Generator\b`),
		Replacement: "hugo.Generator",
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field Generator|\.Hugo\.Generator)`,
		),
	},
	{
		// .Hugo.Version — same deprecation; use hugo.Version instead.
		ID:          "hugo-version-dot",
		Description: "Replace .Hugo.Version with hugo.Version",
		Source:      "Hugo 0.120+ migration: .Hugo namespace moved to hugo template package",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\.\s*Hugo\s*\.\s*Version\b`),
		Replacement: "hugo.Version",
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field Version|\.Hugo\.Version)`,
		),
	},
	{
		// .Hugo.Environment — deprecated; use hugo.Environment.
		ID:          "hugo-environment-dot",
		Description: "Replace .Hugo.Environment with hugo.Environment",
		Source:      "Hugo 0.120+ migration: .Hugo namespace moved to hugo template package",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\.\s*Hugo\s*\.\s*Environment\b`),
		Replacement: "hugo.Environment",
	},
	{
		// .Hugo.CommitHash — deprecated; replace with empty string.
		ID:          "hugo-commithash-dot",
		Description: "Replace .Hugo.CommitHash with empty string",
		Source:      "Hugo 0.120+ migration: .Hugo namespace moved to hugo template package",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\.\s*Hugo\s*\.\s*CommitHash\b`),
		Replacement: `""`,
	},
	{
		// .Hugo.BuildDate — deprecated; replace with now.
		ID:          "hugo-builddate-dot",
		Description: "Replace .Hugo.BuildDate with now",
		Source:      "Hugo 0.120+ migration: .Hugo namespace moved to hugo template package",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\.\s*Hugo\s*\.\s*BuildDate\b`),
		Replacement: "now",
	},
	{
		// os.Getenv — disabled in non-server builds for security.
		// Replace with empty string since env vars are not available in SSG.
		ID:          "os-getenv",
		Description: `Replace os.Getenv calls with empty string (not available in SSG)`,
		Source:      "Hugo security model: os.Getenv is not available for tenant SSG builds",
		Risk:        "medium",
		Pattern:     regexp.MustCompile(`os\.Getenv\s+"[^"]*"`),
		Replacement: `""`,
	},
	{
		// .Site.RSSLink — removed in Hugo 0.114+.
		// Replaced by OutputFormats.Get "RSS" pipeline, but for compat
		// we substitute the standard /index.xml path.
		ID:          "site-rsslink",
		Description: "Replace .Site.RSSLink with /index.xml (removed in Hugo 0.114+)",
		Source:      "Hugo release history: .Site.RSSLink removed; RSS output lives at index.xml by convention",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\.Site\s*\.\s*RSSLink\b`),
		Replacement: `"/index.xml"`,
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field RSSLink|\.Site\.RSSLink)`,
		),
	},
	{
		// .Site.DisqusShortname — removed in Hugo 0.120+.
		// Replaced by .Site.Config.Services.Disqus.Shortname, but since
		// we don't configure Disqus, replace with empty string so the
		// conditional block evaluates to false.
		ID:          "site-disqusshortname",
		Description: "Replace .Site.DisqusShortname with empty string (removed in Hugo 0.120+)",
		Source:      "Hugo 0.120+ deprecation: site.DisqusShortname moved under site.Config.Services",
		Risk:        "medium",
		Pattern:     regexp.MustCompile(`\.Site\s*\.\s*DisqusShortname\b`),
		Replacement: `""`,
	},
	{
		// .Site.GoogleAnalytics — removed in Hugo 0.120+.
		// Replaced by .Site.Config.Services.GoogleAnalytics.ID.
		ID:          "site-googleanalytics",
		Description: "Replace .Site.GoogleAnalytics with empty string (removed in Hugo 0.120+)",
		Source:      "Hugo 0.120+ deprecation: site.GoogleAnalytics moved under site.Config.Services",
		Risk:        "medium",
		Pattern:     regexp.MustCompile(`\.Site\s*\.\s*GoogleAnalytics\b`),
		Replacement: `""`,
	},
	{
		// .Site.Author — removed in Hugo 0.120+.
		// Was a map, now lives in .Site.Params.author. Replace with
		// .Site.Params.author so themes that iterate over it still work.
		ID:          "site-author",
		Description: "Replace .Site.Author with .Site.Params.author (removed in Hugo 0.120+)",
		Source:      "Hugo 0.120+ deprecation: site.Author moved to params",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\.Site\s*\.\s*Author\b`),
		Replacement: `.Site.Params.author`,
	},
	{
		// .Site.Social — removed in Hugo 0.120+.
		// Was a map, now lives in .Site.Params.social.
		ID:          "site-social",
		Description: "Replace .Site.Social with .Site.Params.social (removed in Hugo 0.120+)",
		Source:      "Hugo 0.120+ deprecation: site.Social moved to params",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\.Site\s*\.\s*Social\b`),
		Replacement: `.Site.Params.social`,
	},
	{
		// Some older/simple themes use .Term on taxonomy/list pages. In current
		// Hugo this is not available on every list page; .Title is the stable
		// display value for section/taxonomy/list contexts.
		ID:          "page-term-title",
		Description: "Replace .Term with .Title on list/taxonomy pages",
		Source:      "Hugo page API: .Title is stable across section, taxonomy, and list pages",
		Risk:        "medium",
		Pattern:     regexp.MustCompile(`\.\s*Term\b`),
		Replacement: `.Title`,
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field Term|\.Term)`,
		),
	},
	{
		// Some list/taxonomy templates read .Taxonomy on generic list pages. Hugo
		// exposes taxonomy metadata under .Data; .Data.Singular is the stable
		// display key when available and renders empty on plain section lists.
		ID:          "page-taxonomy-data-singular",
		Description: "Replace .Taxonomy with .Data.Singular on list/taxonomy pages",
		Source:      "Hugo page API: taxonomy metadata is exposed through .Data on taxonomy/list pages",
		Risk:        "medium",
		Pattern:     regexp.MustCompile(`\.\s*Taxonomy\b`),
		Replacement: `.Data.Singular`,
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field Taxonomy|\.Taxonomy)`,
		),
	},
	{
		// Older themes sometimes expect each pager in .Pagers to expose
		// .IsCurrent. Current Hugo pagers expose page numbers; when pagination
		// partials receive .Paginator as context, the outer paginator is $.
		ID:          "pager-iscurrent-page-number",
		Description: "Replace pager .IsCurrent checks with PageNumber comparison",
		Source:      "Hugo pager API: compare .PageNumber with the current paginator PageNumber",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`{{\s*if\s+\.IsCurrent\s*}}`),
		Replacement: `{{ if eq .PageNumber $.PageNumber }}`,
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field IsCurrent|\.IsCurrent)`,
		),
	},
	{
		// Older pager templates may render each pager's .Number. Hugo's pager
		// page objects expose .PageNumber in current releases.
		ID:          "pager-number-page-number",
		Description: "Replace pager .Number with .PageNumber",
		Source:      "Hugo pager API: page objects expose PageNumber",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`{{-?\s*\.\s*Number\s*-?}}`),
		Replacement: `{{ .PageNumber }}`,
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field Number|\.Number)`,
		),
	},
	{
		// Older Hugo themes often used site.GetPage "page" "slug". With
		// branch bundles and duplicate slugs, current Hugo can treat that
		// reference as ambiguous. A leading slash keeps root content pages exact.
		ID:          "site-getpage-page-root-path",
		Description: `Replace site.GetPage "page" "slug" with absolute root page paths`,
		Source:      "Hugo page lookup: absolute paths avoid ambiguous page references",
		Risk:        "medium",
		Pattern:     regexp.MustCompile(`site\s*\.\s*GetPage\s+"page"\s+"([^"/]+)"`),
		Replacement: `site.GetPage "/${1}"`,
		ErrorPattern: regexp.MustCompile(
			`(?i)(page reference .* ambiguous|error calling GetPage|site\.GetPage)`,
		),
	},
	{
		// CMS exports per-page author as a string for PaperMod compatibility.
		// Themes that expect an object can read the flat alias instead.
		ID:          "params-author-avatar",
		Description: "Replace .Params.author.avatar with .Params.author_avatar",
		Source:      "CMS front matter compatibility: author is exported as a PaperMod-compatible string plus flat aliases",
		Risk:        "medium",
		Pattern:     regexp.MustCompile(`\.\s*Params\s*\.\s*author\s*\.\s*avatar\b`),
		Replacement: `.Params.author_avatar`,
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field avatar|author\.avatar|author is string|type string)`,
		),
	},
	{
		// Same object-vs-string author compatibility as above.
		ID:          "params-author-name",
		Description: "Replace .Params.author.name with .Params.author",
		Source:      "CMS front matter compatibility: author is exported as a PaperMod-compatible string plus flat aliases",
		Risk:        "medium",
		Pattern:     regexp.MustCompile(`\.\s*Params\s*\.\s*author\s*\.\s*name\b`),
		Replacement: `.Params.author`,
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field name|author\.name|author is string|type string)`,
		),
	},
	{
		// Several platform-native Go themes were authored against our GoEngine
		// helper named "contains". Hugo's equivalent template function is "in".
		ID:          "func-contains-in",
		Description: "Replace GoEngine contains helper with Hugo in",
		Source:      "Hugo collections API: use collections.In/in for membership checks",
		Risk:        "low",
		Pattern:     regexp.MustCompile(`\bcontains\s+`),
		Replacement: `in `,
		ErrorPattern: regexp.MustCompile(
			`(?i)function "contains" not defined`,
		),
	},
	{
		// Pang-style helper partials assign .Params.author into $author and then
		// read $author.name. CMS keeps .Params.author as a string for PaperMod, so
		// use the value directly in the workspace copy.
		ID:          "var-author-name",
		Description: "Replace $author.name with $author for string author params",
		Source:      "CMS front matter compatibility: author is exported as a string for broad theme support",
		Risk:        "medium",
		Pattern:     regexp.MustCompile(`\$author\s*\.\s*name\b`),
		Replacement: `$$author`,
		ErrorPattern: regexp.MustCompile(
			`(?i)(can't evaluate field name|author is string|type string)`,
		),
	},
	{
		// Some already-materialized legacy author partials can be left with an
		// empty assignment after older compatibility rewrites. Hugo parses that
		// as "missing value for command"; restore the intended $author value so
		// retry builds can continue without hand-editing the theme copy.
		ID:          "var-author-name-empty",
		Description: "Fill empty $author_name assignment with $author",
		Source:      "CMS front matter compatibility: repair incomplete legacy author partial rewrites",
		Risk:        "medium",
		Pattern:     regexp.MustCompile(`{{-?\s*\$author_name\s*:=\s*}}`),
		Replacement: `{{- $$author_name := $$author }}`,
		ErrorPattern: regexp.MustCompile(
			`(?i)(missing value for command|author\.html)`,
		),
	},
}

// PatchThemeCompatOptions controls theme compatibility patching.
type PatchThemeCompatOptions struct {
	// WorkDir is the Hugo workspace root.
	WorkDir string
	// ThemeName is the theme directory name under themes/.
	ThemeName string
	// Log is an optional logger.
	Log func(format string, args ...any)
}

// PatchThemeCompat scans and patches theme template files for known
// Hugo compatibility issues. It operates on the workspace copy so the
// original theme is never modified.
//
// Returns a report of all patches applied. Safe to call with empty
// ThemeName (returns immediately with zero report).
func PatchThemeCompat(opts PatchThemeCompatOptions) (*ThemeCompatReport, error) {
	return patchThemeCompatWithPatches(opts, knownPatches)
}

// PatchThemeCompatForBuildError applies only rules whose error trigger matches
// the Hugo output. It is used after a failed build and is intentionally limited
// to one retry by the caller.
func PatchThemeCompatForBuildError(opts PatchThemeCompatOptions, hugoOutput string) (*ThemeCompatReport, error) {
	var patches []ThemeCompatPatch
	for _, patch := range knownPatches {
		if patch.ErrorPattern == nil || !patch.ErrorPattern.MatchString(hugoOutput) {
			continue
		}
		if patch.Risk == "high" {
			continue
		}
		patches = append(patches, patch)
	}
	if len(patches) == 0 {
		return &ThemeCompatReport{}, nil
	}
	return patchThemeCompatWithPatches(opts, patches)
}

func patchThemeCompatWithPatches(opts PatchThemeCompatOptions, patches []ThemeCompatPatch) (*ThemeCompatReport, error) {
	report := &ThemeCompatReport{}
	logf := opts.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}

	if opts.ThemeName == "" || opts.WorkDir == "" || len(patches) == 0 {
		return report, nil
	}

	layoutsDir := filepath.Join(opts.WorkDir, "themes", opts.ThemeName, "layouts")
	info, err := os.Stat(layoutsDir)
	if err != nil || !info.IsDir() {
		// Theme has no layouts/ — nothing to patch.
		return report, nil
	}

	// If the theme is a symlink, we need to make a writable copy first.
	// Check if the themes/<name> path is a symlink.
	themeRoot := filepath.Join(opts.WorkDir, "themes", opts.ThemeName)
	linkTarget, linkErr := os.Readlink(themeRoot)
	if linkErr == nil && linkTarget != "" {
		// It's a symlink — we need to replace it with a copy to safely patch.
		logf("[compat] theme %s is symlinked to %s; copying for patching", opts.ThemeName, linkTarget)
		if err := os.Remove(themeRoot); err != nil {
			return report, fmt.Errorf("compat: remove symlink: %w", err)
		}
		if err := copyDir(linkTarget, themeRoot); err != nil {
			return report, fmt.Errorf("compat: copy theme for patching: %w", err)
		}
	}

	if err := applyThemeSpecificCompat(opts, report, logf); err != nil {
		return report, err
	}

	err = filepath.WalkDir(layoutsDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // skip unreadable entries
		}
		if d.IsDir() {
			return nil
		}
		if !isHugoTemplateFile(d.Name()) {
			return nil
		}

		report.FilesScanned++

		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil // skip unreadable files
		}
		content := string(data)
		original := content
		patched := false

		for _, patch := range patches {
			if patch.Pattern.MatchString(content) {
				content = patch.Pattern.ReplaceAllString(content, patch.Replacement)
				rel, _ := filepath.Rel(opts.WorkDir, path)
				report.PatchesApplied = append(report.PatchesApplied, ThemeCompatPatchEntry{
					File:    rel,
					PatchID: patch.ID,
					Desc:    fmt.Sprintf("%s [risk=%s source=%s]", patch.Description, patch.Risk, patch.Source),
				})
				logf("[compat] patched %s: %s risk=%s source=%s", rel, patch.ID, patch.Risk, patch.Source)
				patched = true
			}
		}

		if patched && content != original {
			report.FilesPatched++
			if writeErr := os.WriteFile(path, []byte(content), 0o644); writeErr != nil {
				return fmt.Errorf("compat: write patched file %s: %w", path, writeErr)
			}
		}

		return nil
	})

	if err != nil {
		return report, fmt.Errorf("compat: walk theme layouts: %w", err)
	}

	logf("[compat] scanned %d files, patched %d, %d patches applied",
		report.FilesScanned, report.FilesPatched, len(report.PatchesApplied))
	return report, nil
}

func applyThemeSpecificCompat(opts PatchThemeCompatOptions, report *ThemeCompatReport, logf func(string, ...any)) error {
	if !strings.EqualFold(strings.TrimSpace(opts.ThemeName), "pang") {
		return nil
	}
	indexPath := filepath.Join(opts.WorkDir, "themes", opts.ThemeName, "layouts", "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		return nil
	}
	disabledPath := indexPath + ".cms-disabled"
	_ = os.Remove(disabledPath)
	if err := os.Rename(indexPath, disabledPath); err != nil {
		return fmt.Errorf("compat: disable pang root index: %w", err)
	}
	rel, _ := filepath.Rel(opts.WorkDir, indexPath)
	report.PatchesApplied = append(report.PatchesApplied, ThemeCompatPatchEntry{
		File:    rel,
		PatchID: "pang-disable-root-index",
		Desc:    "Disable pang root index so CMS runtime home list can render [risk=medium source=CMS home list fallback]",
	})
	report.FilesPatched++
	logf("[compat] disabled %s: pang-disable-root-index", rel)
	return nil
}

func isHugoTemplateFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html", ".xml", ".json", ".rss", ".atom", ".amp":
		return true
	default:
		return false
	}
}
