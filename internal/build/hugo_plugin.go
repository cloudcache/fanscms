package build

// hugo_plugin.go — BuildPlugin implementation that delegates to the Hugo binary
//
// HugoPlugin mounts the tenant's theme into the Hugo workspace and invokes
// `hugo --source=<contentDir> --destination=<outputDir>`.  It is intentionally
// thin: it owns only the "call Hugo, capture output" step; everything else
// (content export, paid-content post-processing, atomic swap) lives in the
// BuildFramework (framework.go).
//
// Theme mounting
// ──────────────
// Hugo requires themes to live at <contentDir>/themes/<name>/.
// We create a symlink from that path to ThemeDir so we never copy theme files.
// If the filesystem does not support symlinks (rare in containers), we fall back
// to a recursive copy.
//
// Output streaming
// ────────────────
// Hugo's combined stdout+stderr is streamed line-by-line to ctx.Log (if set).
// Every line is simultaneously captured in an in-memory buffer so we can:
//   a) extract the "Pages | N" count from the stats table Hugo prints
//   b) collect WARN lines as non-fatal build warnings
//   c) include the full output in the error when Hugo exits non-zero
//
// Output parsing
// ──────────────
// Hugo writes a stats table at the end of a successful build:
//
//   | EN
//   Pages            |  42
//   Paginator pages  |   0
//   Non-page files   |   0
//
// We extract the "Pages" count with a simple regex so BuildFramework can report
// pagesBuilt without an extra file-system walk.

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HugoPlugin implements BuildPlugin using the system Hugo binary.
type HugoPlugin struct {
	// HugoBin is the path to the hugo executable.
	// Defaults to "hugo" (resolved via $PATH).
	// Override when hugo lives at a specific path, e.g. /usr/local/bin/hugo.
	HugoBin string

	// ExtraArgs are appended to every `hugo` invocation after the built-in flags.
	// Example: []string{"--minify"} or []string{"--gc", "--cleanDestinationDir"}.
	ExtraArgs []string

	// Optional package proxy / registry settings for external dependencies.
	GoProxy     string
	GoNoSumDB   string
	GoPrivate   string
	NPMRegistry string

	// cached installed Hugo version (populated once via sync.Once)
	versionOnce sync.Once
	version     string // e.g. "0.74.3"
}

// NewHugoPlugin returns a HugoPlugin with default settings.
func NewHugoPlugin() *HugoPlugin {
	return &HugoPlugin{HugoBin: "hugo"}
}

// NewHugoPluginFromConfig creates a HugoPlugin from the build configuration.
func NewHugoPluginFromConfig(cfg HugoConfig) *HugoPlugin {
	bin := cfg.Bin
	if bin == "" {
		bin = "hugo"
	}
	return &HugoPlugin{
		HugoBin:     bin,
		ExtraArgs:   cfg.ExtraArgs,
		GoProxy:     cfg.GoProxy,
		GoNoSumDB:   cfg.GoNoSumDB,
		GoPrivate:   cfg.GoPrivate,
		NPMRegistry: cfg.NPMRegistry,
	}
}

// Name returns "hugo".
func (h *HugoPlugin) Name() string { return "hugo" }

// Available reports whether the hugo binary can be found and executed.
func (h *HugoPlugin) Available() bool {
	bin := h.hugoBin()
	_, err := exec.LookPath(bin)
	return err == nil
}

// Build mounts the theme, runs Hugo, and returns the result.
//
// Hugo's stdout+stderr is streamed to ctx.Log line-by-line in real time.
// On failure the full output (up to 8 KB) is embedded in the returned error
// so it survives the call stack and lands in the build notification.
func (h *HugoPlugin) Build(ctx PluginBuildContext) (*PluginBuildResult, error) {
	start := time.Now()

	normalizedCtx, err := normalizeHugoPluginBuildContextPaths(ctx)
	if err != nil {
		return nil, fmt.Errorf("hugo: normalize build paths: %w", err)
	}
	ctx = normalizedCtx

	// 0. Log installed Hugo version (cached after first call).
	installedVer := h.installedVersion()
	if ctx.Log != nil {
		ctx.Log(fmt.Sprintf("[hugo] version: %s", installedVer))
	}

	// 1. Mount theme at <contentDir>/themes/<name>/
	if ctx.ThemeName != "" && ctx.ThemeDir != "" {
		if err := h.mountTheme(ctx.ContentDir, ctx.ThemeName, ctx.ThemeDir); err != nil {
			return nil, fmt.Errorf("hugo: mount theme %q: %w", ctx.ThemeName, err)
		}

		// Check theme.toml min_version before invoking Hugo.
		// Hugo older than min_version panics inside loadConfig instead of
		// printing a useful error; we catch that here and fail fast with a
		// clear message so operators know to upgrade Hugo.
		if minVer, err := readThemeMinVersion(ctx.ThemeDir); err == nil && minVer != "" {
			if installedVer != "" && compareSemver(installedVer, minVer) < 0 {
				return nil, fmt.Errorf(
					"hugo: theme %q requires Hugo >= %s but installed version is %s — upgrade Hugo on this server",
					ctx.ThemeName, minVer, installedVer,
				)
			}
			if ctx.Log != nil {
				ctx.Log(fmt.Sprintf("[hugo] theme min_version=%s installed=%s ok", minVer, installedVer))
			}
		}
	}

	// 1b. Apply compatibility patches to theme templates.
	// Must run AFTER mountTheme so the workspace copy exists.
	if ctx.ThemeName != "" {
		compatLog := func(format string, args ...any) {
			if ctx.Log != nil {
				ctx.Log(fmt.Sprintf(format, args...))
			}
		}
		if report, err := PatchThemeCompat(PatchThemeCompatOptions{
			WorkDir:   ctx.ContentDir,
			ThemeName: ctx.ThemeName,
			Log:       compatLog,
		}); err != nil {
			if ctx.Log != nil {
				ctx.Log(fmt.Sprintf("[compat] error (non-fatal): %v", err))
			}
		} else if len(report.PatchesApplied) > 0 {
			if ctx.Log != nil {
				ctx.Log(fmt.Sprintf("[compat] applied %d patches across %d files",
					len(report.PatchesApplied), report.FilesPatched))
			}
		}
	}

	// 2. Build the hugo command.
	// No --logLevel / --quiet flags: Hugo's default output is captured by
	// LogSink and written to the build log, giving operators full visibility.
	// Callers who want quieter logs can pass "--quiet" via HugoConfig.ExtraArgs.
	//
	// --theme is passed explicitly on the command line in addition to being
	// written to config.yaml.  CLI flags take priority over config file values
	// in Hugo, so this guards against any config.yaml parsing edge cases.
	args := []string{
		"--source", ctx.ContentDir,
		"--destination", ctx.OutputDir,
		"--templateMetrics",
	}
	if ctx.ThemeName != "" {
		args = append(args, "--theme", ctx.ThemeName)
	}
	// Only pass --baseURL when we have a proper absolute URL.
	// Hugo accepts "https://..." or "http://..." or plain "/".
	// Invalid values (e.g. "/@slug") cause a nil pointer panic inside Hugo's
	// loadConfig; they must never reach the CLI.
	if isAbsoluteURL(ctx.BaseURL) {
		args = append(args, "--baseURL", ctx.BaseURL)
	}
	args = append(args, h.ExtraArgs...)

	bin := h.hugoBin()
	// Hugo 0.92.x initialises Go's module system inside loadConfig.func3(),
	// which requires a writable module cache ($HOME/.cache/hugo_cache by default).
	// When the builder runs as a systemd daemon, $HOME may be unset or the cache
	// directory may not be writable, causing a nil pointer panic at a fixed code
	// address.  Point Hugo's cache to a sub-directory of the workdir (which we
	// know is writable) to avoid the issue entirely.
	//
	// HUGO_CACHEDIR is honoured by Hugo ≥ 0.76 and overrides the default.
	env, moduleEnv, err := prepareModuleBuildEnvironment(ctx.ContentDir)
	if err != nil {
		return nil, fmt.Errorf("hugo: prepare module environment: %w", err)
	}
	env, frontendEnv, err := prepareFrontendBuildEnvironment(ctx.ContentDir, env)
	if err != nil {
		return nil, fmt.Errorf("hugo: prepare frontend environment: %w", err)
	}
	env = h.applyConfiguredDependencyMirrors(env)
	hugoCache := moduleEnv.HugoCacheDir

	// Log diagnostics: full command line + theme symlink status.
	if ctx.Log != nil {
		ctx.Log(fmt.Sprintf("[hugo] exec: %s %s", bin, strings.Join(args, " ")))
		ctx.Log(fmt.Sprintf("[hugo] workdir: %s", ctx.ContentDir))
		ctx.Log(fmt.Sprintf("[hugo] cache: %s", hugoCache))
		if moduleEnv.RequiresHugoModules {
			ctx.Log(fmt.Sprintf("[hugo] module env: prepared=%v home=%s gopath=%s gomodcache=%s gocache=%s mounts=%v custom_outputs=%v",
				moduleEnv.Prepared,
				moduleEnv.HomeDir,
				moduleEnv.GoPath,
				moduleEnv.GoModCache,
				moduleEnv.GoBuildCache,
				moduleEnv.RequiresModuleMounts,
				moduleEnv.RequiresCustomOutput,
			))
		}
		if frontendEnv.RequiresNode || frontendEnv.RequiresPostCSS || frontendEnv.RequiresTailwind {
			ctx.Log(fmt.Sprintf("[hugo] frontend env: prepared=%v node=%v npm=%v postcss=%v tailwind=%v node_modules_bin=%s npm_cache=%s",
				frontendEnv.Prepared,
				frontendEnv.NodeBinaryAvailable,
				frontendEnv.NPMBinaryAvailable,
				frontendEnv.PostCSSBinaryAvailable,
				frontendEnv.TailwindBinaryAvailable,
				frontendEnv.NodeModulesBinDir,
				frontendEnv.NPMCacheDir,
			))
		}
		if strings.TrimSpace(h.GoProxy) != "" || strings.TrimSpace(h.NPMRegistry) != "" {
			ctx.Log(fmt.Sprintf("[hugo] dependency mirrors: goproxy=%q npm_registry=%q", h.GoProxy, h.NPMRegistry))
		}

		// Verify the themes/<name> symlink or directory is present and followable.
		themeMount := filepath.Join(ctx.ContentDir, "themes", ctx.ThemeName)
		if info, err := os.Stat(themeMount); err == nil {
			ctx.Log(fmt.Sprintf("[hugo] theme mount: %s (isDir=%v)", themeMount, info.IsDir()))
		} else {
			ctx.Log(fmt.Sprintf("[hugo] theme mount: %s MISSING: %v", themeMount, err))
		}
	}

	runHugo := func(attempt string) (string, error) {
		cmd := exec.CommandContext(ctx.Ctx, bin, args...)
		cmd.Dir = ctx.ContentDir
		cmd.Env = env

		pr, pw := io.Pipe()
		var outBuf bytes.Buffer
		cmd.Stdout = pw
		cmd.Stderr = pw

		logDone := make(chan struct{})
		go func() {
			defer close(logDone)
			scanner := bufio.NewScanner(pr)
			for scanner.Scan() {
				line := scanner.Text()
				outBuf.WriteString(line + "\n")
				if ctx.Log != nil {
					ctx.Log("[hugo] " + line)
				}
			}
		}()

		if ctx.Log != nil && attempt != "" {
			ctx.Log(fmt.Sprintf("[hugo] run attempt: %s", attempt))
		}
		runErr := cmd.Run()
		pw.Close()
		<-logDone
		return outBuf.String(), runErr
	}

	// 3. Run Hugo. If a known compatibility error still surfaces, patch the
	// workspace copy and retry once. The retry is deliberately bounded so a
	// broken theme cannot loop forever.
	output, runErr := runHugo("initial")
	if runErr != nil && ctx.ThemeName != "" {
		compatLog := func(format string, args ...any) {
			if ctx.Log != nil {
				ctx.Log(fmt.Sprintf(format, args...))
			}
		}
		report, patchErr := PatchThemeCompatForBuildError(PatchThemeCompatOptions{
			WorkDir:   ctx.ContentDir,
			ThemeName: ctx.ThemeName,
			Log:       compatLog,
		}, output)
		if patchErr != nil {
			if ctx.Log != nil {
				ctx.Log(fmt.Sprintf("[compat] retry patch error (non-fatal): %v", patchErr))
			}
		} else if len(report.PatchesApplied) > 0 {
			if ctx.Log != nil {
				ctx.Log(fmt.Sprintf("[compat] retrying Hugo after %d error-triggered patches across %d files",
					len(report.PatchesApplied), report.FilesPatched))
			}
			output, runErr = runHugo("compat-retry")
		}
	}

	// 3b. Content fault isolation. A single malformed content file (bad shortcode,
	// broken front matter) makes Hugo exit non-zero and would block the whole site.
	// Remove the offending content from the ephemeral build tree and retry, so the
	// rest of the site still publishes. Bounded to avoid looping on theme errors.
	quarantined := make([]string, 0, 1)
	const maxQuarantineAttempts = 5
	for attempt := 0; runErr != nil && attempt < maxQuarantineAttempts; attempt++ {
		removed := quarantineFailedContent(ctx.ContentDir, output)
		if removed == "" {
			break
		}
		quarantined = append(quarantined, removed)
		if ctx.Log != nil {
			ctx.Log(fmt.Sprintf("[quarantine] removed failing content file %q; retrying build without it", removed))
		}
		output, runErr = runHugo(fmt.Sprintf("content-quarantine-%d", attempt+1))
	}

	if runErr != nil {
		// Embed Hugo output so ParseBuildError can extract file/line info.
		const maxSnippet = 8 * 1024
		if len(output) > maxSnippet {
			output = output[:maxSnippet] + "\n…(output truncated)"
		}
		return nil, fmt.Errorf("hugo: build failed: %w\n--- hugo output ---\n%s", runErr, output)
	}

	// 5. Parse output for page count, warnings, and template metrics.
	pagesBuilt, warnings, templateMetrics := h.parseOutput(output)

	if len(quarantined) > 0 {
		warnings = append(warnings, fmt.Sprintf("已跳过 %d 个导致构建失败的内容文件: %s",
			len(quarantined), strings.Join(quarantined, ", ")))
	}

	return &PluginBuildResult{
		PagesBuilt:      pagesBuilt,
		Quarantined:     len(quarantined),
		Warnings:        warnings,
		TemplateMetrics: templateMetrics,
		Duration:        time.Since(start),
	}, nil
}

// quarantineFailedContent finds the first existing content file referenced by a
// Hugo error and removes it from the build tree. Only files under <contentDir>/content
// are eligible (never themes/layouts). Returns the removed path relative to the
// content root, or "" when nothing was found.
func quarantineFailedContent(contentDir, output string) string {
	contentRoot, err := filepath.Abs(filepath.Join(contentDir, "content"))
	if err != nil {
		return ""
	}
	candidate := firstContentCandidate(output, contentDir, contentRoot, true)
	if candidate == "" {
		candidate = firstContentCandidate(output, contentDir, contentRoot, false)
	}
	if candidate == "" {
		return ""
	}
	if err := os.Remove(candidate); err != nil {
		return ""
	}
	if rel, err := filepath.Rel(contentRoot, candidate); err == nil {
		return filepath.ToSlash(rel)
	}
	return filepath.Base(candidate)
}

var (
	quarantinePathRe  = regexp.MustCompile(`(?i)[^\s"':]+?\.(?:md|markdown)`)
	quarantineErrorRe = regexp.MustCompile(`(?i)(error|failed|panic|unable to|cannot|execute of template)`)
)

// firstContentCandidate scans Hugo output for a .md/.markdown path that resolves
// inside contentRoot. When errorLinesOnly is true, only lines that look like an
// error are considered (reduces collateral removal from WARN lines).
func firstContentCandidate(output, contentDir, contentRoot string, errorLinesOnly bool) string {
	for _, line := range strings.Split(output, "\n") {
		if errorLinesOnly && !quarantineErrorRe.MatchString(line) {
			continue
		}
		for _, raw := range quarantinePathRe.FindAllString(line, -1) {
			p := strings.Trim(raw, `.,;:()[]{}<>"'`)
			if p == "" {
				continue
			}
			if !filepath.IsAbs(p) {
				p = filepath.Join(contentDir, p)
			}
			abs, err := filepath.Abs(p)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(contentRoot, abs)
			if err != nil {
				continue
			}
			rel = filepath.ToSlash(rel)
			if rel == ".." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
				continue
			}
			if strings.HasPrefix(rel, "themes/") || strings.HasPrefix(rel, "layouts/") {
				continue
			}
			if info, statErr := os.Stat(abs); statErr == nil && !info.IsDir() {
				return abs
			}
		}
	}
	return ""
}

func normalizeHugoPluginBuildContextPaths(ctx PluginBuildContext) (PluginBuildContext, error) {
	var err error
	if strings.TrimSpace(ctx.ContentDir) != "" {
		ctx.ContentDir, err = filepath.Abs(ctx.ContentDir)
		if err != nil {
			return ctx, err
		}
	}
	if strings.TrimSpace(ctx.OutputDir) != "" {
		ctx.OutputDir, err = filepath.Abs(ctx.OutputDir)
		if err != nil {
			return ctx, err
		}
	}
	if strings.TrimSpace(ctx.ThemeDir) != "" {
		ctx.ThemeDir, err = filepath.Abs(ctx.ThemeDir)
		if err != nil {
			return ctx, err
		}
	}
	return ctx, nil
}

func (h *HugoPlugin) applyConfiguredDependencyMirrors(env []string) []string {
	envMap := envMapFromList(env)
	if strings.TrimSpace(h.GoProxy) != "" {
		envMap["GOPROXY"] = strings.TrimSpace(h.GoProxy)
	}
	if strings.TrimSpace(h.GoNoSumDB) != "" {
		envMap["GONOSUMDB"] = strings.TrimSpace(h.GoNoSumDB)
	}
	if strings.TrimSpace(h.GoPrivate) != "" {
		envMap["GOPRIVATE"] = strings.TrimSpace(h.GoPrivate)
	}
	if strings.TrimSpace(h.NPMRegistry) != "" {
		registry := strings.TrimSpace(h.NPMRegistry)
		envMap["NPM_CONFIG_REGISTRY"] = registry
		envMap["npm_config_registry"] = registry
		envMap["YARN_NPM_REGISTRY_SERVER"] = registry
	}
	return envListFromMap(envMap)
}

// ---------------------------------------------------------------------------
// Theme mounting
// ---------------------------------------------------------------------------

func (h *HugoPlugin) mountTheme(contentDir, themeName, themeDir string) error {
	// Resolve themeDir to an absolute path so the symlink target is unambiguous
	// regardless of the process working directory when Hugo runs.
	absThemeDir, err := filepath.Abs(themeDir)
	if err != nil {
		return fmt.Errorf("resolve theme dir %q: %w", themeDir, err)
	}

	// Verify the source actually exists before we attempt to link/copy.
	// os.Symlink succeeds for non-existent targets (dangling symlink), so we
	// must check explicitly — otherwise Hugo fails with "module not found".
	if _, err := os.Stat(absThemeDir); err != nil {
		return fmt.Errorf("theme source directory %q not found: %w", absThemeDir, err)
	}

	themesRoot := filepath.Join(contentDir, "themes")
	if err := os.MkdirAll(themesRoot, 0o755); err != nil {
		return err
	}
	target := filepath.Join(themesRoot, themeName)

	// Remove stale link/dir from a previous run.
	_ = os.RemoveAll(target)

	// Try symlink first (fast, no disk copy).
	if symlinkErr := os.Symlink(absThemeDir, target); symlinkErr == nil {
		// Verify the link is actually followable (not dangling after all).
		if _, statErr := os.Stat(target); statErr == nil {
			return nil
		}
		// Symlink was created but target still not reachable — fall through to copy.
		_ = os.Remove(target)
	}

	// Fallback: recursive copy (needed on some overlay filesystems or when
	// the theme dir is on a different mount point than the workspace).
	return copyDir(absThemeDir, target)
}

// ---------------------------------------------------------------------------
// Output parsing
// ---------------------------------------------------------------------------

// hugoPageLineRE matches lines like "Pages            |  42"
var hugoPageLineRE = regexp.MustCompile(`(?i)^\s*pages\s*\|\s*(\d+)`)

// hugoWarnRE matches Hugo WARN / WARNING lines.
var hugoWarnRE = regexp.MustCompile(`(?i)^(warn|warning)\b`)

func (h *HugoPlugin) parseOutput(output string) (pagesBuilt int, warnings []string, templateMetrics []TemplateMetric) {
	inTemplateMetrics := false
	seenTemplateMetric := false
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		if m := hugoPageLineRE.FindStringSubmatch(line); m != nil {
			if n, err := strconv.Atoi(strings.TrimSpace(m[1])); err == nil {
				pagesBuilt = n
			}
			continue
		}
		if hugoWarnRE.MatchString(line) {
			warnings = append(warnings, strings.TrimSpace(line))
		}
		switch {
		case strings.Contains(line, "Template Metrics:"):
			inTemplateMetrics = true
		case inTemplateMetrics:
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				if seenTemplateMetric {
					inTemplateMetrics = false
				}
				continue
			}
			if metric, ok := parseTemplateMetricLine(line); ok {
				templateMetrics = append(templateMetrics, metric)
				seenTemplateMetric = true
			}
		}
	}
	return pagesBuilt, warnings, templateMetrics
}

func parseTemplateMetricLine(line string) (TemplateMetric, bool) {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) < 8 {
		return TemplateMetric{}, false
	}

	totalCount, err := strconv.Atoi(fields[len(fields)-2])
	if err != nil {
		return TemplateMetric{}, false
	}
	cachedCount, err := strconv.Atoi(fields[len(fields)-3])
	if err != nil {
		return TemplateMetric{}, false
	}
	percentCached, err := strconv.ParseFloat(strings.TrimSuffix(fields[len(fields)-4], "%"), 64)
	if err != nil {
		return TemplateMetric{}, false
	}
	cachePotential, err := strconv.Atoi(fields[len(fields)-5])
	if err != nil {
		return TemplateMetric{}, false
	}
	template := fields[len(fields)-1]
	if !strings.Contains(template, ".html") {
		return TemplateMetric{}, false
	}

	return TemplateMetric{
		Template:       template,
		TotalCount:     totalCount,
		CachedCount:    cachedCount,
		CachePotential: cachePotential,
		PercentCached:  percentCached,
	}, true
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func (h *HugoPlugin) hugoBin() string {
	if h.HugoBin != "" {
		return h.HugoBin
	}
	return "hugo"
}

// isAbsoluteURL reports whether s is a valid absolute URL that Hugo accepts as
// --baseURL.  Hugo requires an absolute URL (http:// or https://) or a bare
// root slash ("/"). Anything else — including relative paths, "/@slug" fragments,
// or empty strings — must not be passed; Hugo will panic or produce broken links.
func isAbsoluteURL(s string) bool {
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
}

// installedVersion returns the Hugo version string (e.g. "0.74.3").
// The result is cached after the first call.
func (h *HugoPlugin) installedVersion() string {
	h.versionOnce.Do(func() {
		out, err := exec.Command(h.hugoBin(), "version").Output()
		if err != nil {
			return
		}
		// Hugo version output: "hugo v0.74.3-DA0437B4 linux/amd64 ..."
		// or newer:             "hugo v0.148.2+extended+withdeploy ..."
		if m := hugoVersionNumRE.FindSubmatch(out); m != nil {
			h.version = string(m[1])
		}
	})
	return h.version
}

// hugoVersionNumRE extracts the semver digits from `hugo version` output.
var hugoVersionNumRE = regexp.MustCompile(`hugo v(\d+\.\d+(?:\.\d+)?)`)

// readThemeMinVersion reads the min_version field from a theme's theme.toml.
// Returns ("", nil) when the file does not exist or has no min_version.
func readThemeMinVersion(themeDir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(themeDir, "theme.toml"))
	if err != nil {
		return "", nil // no theme.toml — skip check
	}
	// Simple line-by-line scan; avoids a TOML dependency.
	// Matches: min_version = "0.76" or min_version = "0.76.0"
	re := regexp.MustCompile(`(?m)^\s*min_version\s*=\s*"([^"]+)"`)
	if m := re.FindSubmatch(data); m != nil {
		return strings.TrimSpace(string(m[1])), nil
	}
	return "", nil
}

// compareSemver compares two version strings of the form "X.Y" or "X.Y.Z".
// Returns -1 if a < b, 0 if a == b, +1 if a > b.
// Non-numeric segments are treated as 0.
func compareSemver(a, b string) int {
	pa := splitVer(a)
	pb := splitVer(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

func splitVer(v string) [3]int {
	var parts [3]int
	segs := strings.SplitN(v, ".", 3)
	for i, s := range segs {
		if i >= 3 {
			break
		}
		n, _ := strconv.Atoi(strings.TrimSpace(s))
		parts[i] = n
	}
	return parts
}
