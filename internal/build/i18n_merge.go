package build

// i18n_merge.go — Layer 3 of the theme-fallback architecture.
//
// Merges:
//   - CMS fallback i18n bundle (pkg/build/fallback/i18n/<lang>.toml)
//   - Theme's native i18n dictionary (themes/<name>/i18n/<lang>.toml)
//
// Theme strings WIN over CMS fallback. Result is written to
// <workDir>/i18n/<lang>.toml so Hugo's i18n subsystem picks them up.
//
// For each declared site language, the merge runs once. The output file
// contains the union of keys from both sources; when a key exists in both,
// the theme's value is preserved.
//
// "Partial chrome" set — declared by site but not natively supported by
// theme — is computed as a side-effect and exposed via PartialChromeLangs
// so Layer 4 (HTML post-processor) knows which pages to inject the
// chrome-notice on.
//
// See docs/theme-fallback-architecture.md §6.2.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"cms/pkg/build/fallback"
)

// I18nMergeOptions controls the dictionary merge.
type I18nMergeOptions struct {
	// WorkDir is the Hugo workspace root. Output goes to WorkDir/i18n/<lang>.toml.
	WorkDir string

	// ThemeDir is the active theme directory; may be empty.
	ThemeDir string

	// SiteLangs is the full list of languages the site declares.
	// Every entry results in a written workspace dictionary.
	SiteLangs []string

	// Log is optional, called per merged language for diagnostics.
	Log func(format string, args ...any)
}

// I18nMergeReport summarises the merge.
type I18nMergeReport struct {
	// LangsMerged are the codes for which a workspace dictionary was written.
	LangsMerged []string `json:"langs_merged"`
	// PartialChromeLangs are the languages where the theme has no native
	// dictionary — chrome will fall back to CMS strings, and the chrome-notice
	// post-processor should mark these pages.
	PartialChromeLangs []string `json:"partial_chrome_langs"`
	// FallbackKeyCount records the number of keys pulled from the CMS bundle
	// per language (theme keys are added on top).
	FallbackKeyCount map[string]int `json:"fallback_key_count"`
}

// MergeI18n produces a merged i18n dictionary in WorkDir/i18n/ for every
// declared site language. Returns a report enumerating which languages
// fell back to CMS strings.
func MergeI18n(opts I18nMergeOptions) (*I18nMergeReport, error) {
	if opts.WorkDir == "" {
		return nil, fmt.Errorf("MergeI18n: WorkDir required")
	}
	if len(opts.SiteLangs) == 0 {
		return &I18nMergeReport{}, nil
	}
	logf := opts.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}

	report := &I18nMergeReport{
		FallbackKeyCount: map[string]int{},
	}

	cmsI18n, err := fallback.I18n()
	if err != nil {
		return report, fmt.Errorf("open fallback i18n FS: %w", err)
	}

	outDir := filepath.Join(opts.WorkDir, "i18n")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return report, err
	}

	for _, lang := range opts.SiteLangs {
		merged := map[string]map[string]string{}
		fallbackKeys := 0
		// Apply CMS fallback (lowest priority).
		if entries, err := readTOMLDict(cmsI18n, lang+".toml"); err == nil {
			for k, v := range entries {
				merged[k] = v
				fallbackKeys++
			}
		}
		report.FallbackKeyCount[lang] = fallbackKeys

		// Apply theme dictionary (highest priority — overwrites fallback keys).
		themeFile := filepath.Join(opts.ThemeDir, "i18n", lang+".toml")
		themeProvides := false
		if opts.ThemeDir != "" {
			if info, err := os.Stat(themeFile); err == nil && !info.IsDir() {
				themeProvides = true
				if entries, err := readTOMLDictFromOS(themeFile); err == nil {
					for k, v := range entries {
						merged[k] = v
					}
				}
			}
		}

		if !themeProvides {
			report.PartialChromeLangs = append(report.PartialChromeLangs, lang)
		}

		if err := writeTOMLDict(filepath.Join(outDir, lang+".toml"), merged); err != nil {
			return report, fmt.Errorf("write i18n %s: %w", lang, err)
		}
		report.LangsMerged = append(report.LangsMerged, lang)
		logf("i18n[%s] merged: fallback=%d theme=%v", lang, fallbackKeys, themeProvides)
	}

	return report, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// TOML helpers — Hugo's i18n format is a flat
//
//   [keyname]
//   other = "value"
//
// We parse and emit only that minimal shape; arbitrary plurals are kept
// verbatim by passing through any sub-keys we encounter.
// ─────────────────────────────────────────────────────────────────────────────

// readTOMLDict reads an i18n TOML file from the given fs.FS.
func readTOMLDict(efs fs.FS, name string) (map[string]map[string]string, error) {
	f, err := efs.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	body, err := readAll(f)
	if err != nil {
		return nil, err
	}
	return parseSimpleTOML(string(body))
}

func readTOMLDictFromOS(path string) (map[string]map[string]string, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseSimpleTOML(string(body))
}

// parseSimpleTOML handles the subset of TOML used by Hugo i18n files:
//
//   # comment
//   [section]
//   key = "value"
//
// Returns map[section]map[key]value. Anything we can't parse is silently
// skipped — this keeps the merge resilient against quirky theme dicts.
func parseSimpleTOML(body string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	currentSection := ""
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			currentSection = strings.TrimSpace(line[1 : len(line)-1])
			if _, ok := out[currentSection]; !ok {
				out[currentSection] = map[string]string{}
			}
			continue
		}
		if currentSection == "" {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		// Strip optional surrounding quotes.
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') ||
				(val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		// Unescape minimal sequences.
		val = strings.ReplaceAll(val, `\"`, `"`)
		out[currentSection][key] = val
	}
	return out, nil
}

func writeTOMLDict(path string, dict map[string]map[string]string) error {
	var b strings.Builder
	b.WriteString("# Auto-generated: CMS fallback ∪ theme dictionary.\n")
	b.WriteString("# Theme strings take priority; CMS fills gaps.\n\n")
	// Stable order: sort sections lexicographically.
	sections := make([]string, 0, len(dict))
	for k := range dict {
		sections = append(sections, k)
	}
	sortStringsInPlace(sections)
	for _, section := range sections {
		b.WriteString("[")
		b.WriteString(section)
		b.WriteString("]\n")
		// Stable order for keys within section.
		entries := dict[section]
		keys := make([]string, 0, len(entries))
		for k := range entries {
			keys = append(keys, k)
		}
		sortStringsInPlace(keys)
		for _, k := range keys {
			b.WriteString(k)
			b.WriteString(" = ")
			b.WriteString(quoteTOMLString(entries[k]))
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func quoteTOMLString(s string) string {
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return `"` + escaped + `"`
}

func sortStringsInPlace(s []string) {
	// Avoid pulling in sort just for this single call site — bubble is fine
	// for the few-dozen-string slices we deal with here.
	n := len(s)
	for i := 1; i < n; i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

// readAll is a tiny io.ReadAll alternative without importing io for
// readability of the file's import block.
func readAll(r interface{ Read([]byte) (int, error) }) ([]byte, error) {
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			if err.Error() == "EOF" {
				return buf, nil
			}
			return buf, err
		}
	}
}

// I18nLookup pulls a single key from the merged dictionary on disk.
// Used by the post-processor to render the chrome-notice text in the
// correct language.
func I18nLookup(workDir, lang, key string) string {
	dict, err := readTOMLDictFromOS(filepath.Join(workDir, "i18n", lang+".toml"))
	if err != nil {
		return ""
	}
	if section, ok := dict[key]; ok {
		if v, ok := section["other"]; ok {
			return v
		}
	}
	return ""
}
