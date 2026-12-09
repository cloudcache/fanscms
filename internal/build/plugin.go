package build

// plugin.go — Builder Framework: Plugin interface + context types
//
// Architecture
// ────────────
// BuildFramework orchestrates the full build lifecycle:
//
//   1. ContentExport  — export DB content to plugin-specific file structure
//   2. Plugin.Build   — the SSG engine (Hugo binary, or our Go engine)
//   3. LegacyPostProcess (legacy only) — compatibility HTML injection
//   4. VariantSynthesis                — public blur / protected full
//   5. AtomicSwap                      — promote staging → live
//
// The current Hugo plugin calls the hugo binary directly, giving 100%
// theme compatibility.  The GoEngine plugin (existing SSGBuilder) remains
// available as a fallback and for testing.
//
// Router (separate service) intercepts all HTTP traffic and enforces
// access control using the /public/ and /protected/ directory layout
// produced here.

import (
	"context"
	"time"
)

// LogSink is a callback that receives log lines from a plugin during its build.
// Lines arrive as-is from the plugin's stdout/stderr (one per call).
// The framework wires this to the executor's addLog so lines appear in the
// build log stored in build_jobs.error_log.
type LogSink func(line string)

type BuildPhaseSink func(phase string)

// ---------------------------------------------------------------------------
// Plugin interface
// ---------------------------------------------------------------------------

// BuildPlugin is the interface that every SSG engine must implement.
//
// The framework calls Build with a fully-populated BuildContext that contains
// the exported content directory, theme path, data files, and output target.
// The plugin owns only the "render templates → HTML" step; everything else
// (tenant resolution, variant synthesis, atomic swap) is handled by the
// framework. Legacy HTML post-processing remains only for db_export_legacy
// compatibility builds.
type BuildPlugin interface {
	// Name returns a short identifier used in logs and config ("hugo", "goengine").
	Name() string

	// Build renders the site and writes output to ctx.OutputDir.
	// It must be safe to call concurrently for different tenants.
	Build(ctx PluginBuildContext) (*PluginBuildResult, error)

	// Available reports whether this plugin can run in the current environment
	// (e.g. whether the hugo binary is installed).  The framework falls back to
	// the next plugin in the chain if this returns false.
	Available() bool
}

// ---------------------------------------------------------------------------
// Build context passed to every plugin
// ---------------------------------------------------------------------------

// PluginBuildContext is the data passed from the framework to the plugin.
// All paths are absolute; the plugin must not write outside OutputDir.
type PluginBuildContext struct {
	// ContentDir is the root of the exported Hugo-compatible content tree.
	// Structure:
	//   ContentDir/
	//     content/          ← markdown files with YAML frontmatter
	//     data/             ← JSON data files (platform.json, site.json …)
	//     static/           ← static assets (copied from theme or uploaded)
	//     config.yaml       ← Hugo site config
	ContentDir string

	// ThemeDir is the absolute path to the active theme's layouts/assets.
	// The plugin mounts this at ContentDir/themes/<ThemeName>/ or equivalent.
	// In workspace mode the mounted name is the stable overlay name "active",
	// while ThemeDir still points at the tenant-selected physical theme source.
	ThemeDir string

	// ThemeName is the Hugo-visible mounted theme name.
	// In workspace mode this is the stable overlay name "active".
	ThemeName string

	// OutputDir is where the plugin must write its HTML output.
	// The framework post-processes this directory after Build returns.
	OutputDir string

	// BaseURL is the canonical base URL (e.g. "https://alice.263x.com").
	BaseURL string

	// TenantID / TenantSlug identify the tenant being built.
	TenantID   uint64
	TenantSlug string

	// PerPage is the pagination page size.
	PerPage int

	// Timeout limits this build's execution time.
	Timeout time.Duration

	// Ctx carries cancellation.
	Ctx context.Context

	// Log receives real-time output lines from the plugin (stdout + stderr).
	// May be nil — plugins must nil-check before calling.
	Log LogSink

	// Phase receives build lifecycle markers emitted by the framework.
	// Used to synchronize workspace revision status transitions.
	Phase BuildPhaseSink
}

// PluginBuildResult is returned by Plugin.Build.
type PluginBuildResult struct {
	// PagesBuilt is the number of HTML pages written.
	PagesBuilt int

	// Quarantined is the number of content files skipped because they broke the
	// build (Hugo fault isolation).
	Quarantined int

	// Warnings is a list of non-fatal issues encountered during the build.
	// These are shown in the tenant's build log.
	Warnings []string

	// TemplateMetrics is the plugin-reported template execution summary.
	// For Hugo this is derived from --templateMetrics output.
	TemplateMetrics []TemplateMetric

	// Duration is the wall-clock time the plugin took.
	Duration time.Duration
}

type TemplateMetric struct {
	Template       string  `json:"template"`
	TotalCount     int     `json:"total_count"`
	CachedCount    int     `json:"cached_count"`
	CachePotential int     `json:"cache_potential"`
	PercentCached  float64 `json:"percent_cached"`
}
