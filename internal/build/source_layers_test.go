package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cms/internal/workspace"
)

func TestSyncBaseSourceFromThemeCopiesThemeIntoBaseLayer(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	themeDir := filepath.Join(root, "theme")
	if err := os.MkdirAll(filepath.Join(themeDir, "layouts"), 0o755); err != nil {
		t.Fatalf("mkdir theme layouts: %v", err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.toml"), []byte("name = 'demo'"), 0o644); err != nil {
		t.Fatalf("write theme.toml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "layouts", "single.html"), []byte("single"), 0o644); err != nil {
		t.Fatalf("write single.html: %v", err)
	}

	plan := &BuildWorkspacePlan{
		BaseSourceDir: filepath.Join(root, "source", "base"),
	}
	if err := os.MkdirAll(plan.BaseSourceDir, 0o755); err != nil {
		t.Fatalf("mkdir base source: %v", err)
	}

	if err := syncBaseSourceFromTheme(plan, themeDir, "demo"); err != nil {
		t.Fatalf("syncBaseSourceFromTheme: %v", err)
	}

	for _, rel := range []string{
		filepath.Join("themes", "active", "theme.toml"),
		filepath.Join("themes", "active", "layouts", "single.html"),
		"theme.json",
	} {
		if _, err := os.Stat(filepath.Join(plan.BaseSourceDir, rel)); err != nil {
			t.Fatalf("%s missing: %v", rel, err)
		}
	}

	var meta struct {
		ThemeName        string `json:"theme_name"`
		MountedThemeName string `json:"mounted_theme_name"`
	}
	body, err := os.ReadFile(filepath.Join(plan.BaseSourceDir, "theme.json"))
	if err != nil {
		t.Fatalf("read theme.json: %v", err)
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		t.Fatalf("unmarshal theme.json: %v", err)
	}
	if meta.ThemeName != "demo" {
		t.Fatalf("theme_name = %q, want demo", meta.ThemeName)
	}
	if meta.MountedThemeName != "active" {
		t.Fatalf("mounted_theme_name = %q, want active", meta.MountedThemeName)
	}
}

func TestSyncBaseSourceFromThemeReplacesExistingThemeTree(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	themeDir := filepath.Join(root, "theme")
	if err := os.MkdirAll(filepath.Join(themeDir, "layouts"), 0o755); err != nil {
		t.Fatalf("mkdir theme layouts: %v", err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "layouts", "single.html"), []byte("fresh"), 0o644); err != nil {
		t.Fatalf("write single.html: %v", err)
	}

	plan := &BuildWorkspacePlan{
		BaseSourceDir: filepath.Join(root, "source", "base"),
	}
	stalePath := filepath.Join(plan.BaseSourceDir, "themes", "active", "layouts", "stale.html")
	if err := os.MkdirAll(filepath.Dir(stalePath), 0o755); err != nil {
		t.Fatalf("mkdir stale dir: %v", err)
	}
	if err := os.WriteFile(stalePath, []byte("stale"), 0o644); err != nil {
		t.Fatalf("write stale file: %v", err)
	}

	if err := syncBaseSourceFromTheme(plan, themeDir, "demo"); err != nil {
		t.Fatalf("syncBaseSourceFromTheme: %v", err)
	}

	if _, err := os.Stat(stalePath); !os.IsNotExist(err) {
		t.Fatalf("stale theme file should be removed, got err=%v", err)
	}
}

func TestMaterializeWorkspaceFromSourcesCopiesWorkspaceLayers(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		BaseSourceDir:    filepath.Join(root, "source", "base"),
		OverlaySourceDir: filepath.Join(root, "source", "overlay"),
		RuntimeSourceDir: filepath.Join(root, "source", "runtime"),
		MaterializedDir:  filepath.Join(root, "materialized"),
	}
	for _, dir := range []string{
		filepath.Join(plan.BaseSourceDir, "content", "docs", "base-page"),
		filepath.Join(plan.BaseSourceDir, "config", "_default"),
		filepath.Join(plan.BaseSourceDir, "data"),
		filepath.Join(plan.BaseSourceDir, "layouts", "_default"),
		filepath.Join(plan.BaseSourceDir, "assets"),
		filepath.Join(plan.BaseSourceDir, "i18n"),
		filepath.Join(plan.BaseSourceDir, "static"),
		filepath.Join(plan.BaseSourceDir, "archetypes"),
		filepath.Join(plan.BaseSourceDir, "themes", "active", "layouts"),
		filepath.Join(plan.OverlaySourceDir, "config", "_default"),
		filepath.Join(plan.OverlaySourceDir, "assets"),
		filepath.Join(plan.OverlaySourceDir, "layouts"),
		filepath.Join(plan.OverlaySourceDir, "static"),
		filepath.Join(plan.OverlaySourceDir, "content", "posts", "hello"),
		filepath.Join(plan.RuntimeSourceDir, "themes", "cms-runtime", "layouts", "_default"),
		filepath.Join(plan.RuntimeSourceDir, "data", "cms"),
		filepath.Join(plan.RuntimeSourceDir, "content", "posts", "stub"),
		filepath.Join(plan.RuntimeSourceDir, "i18n"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	for path, body := range map[string]string{
		filepath.Join(plan.BaseSourceDir, "content", "docs", "base-page", "index.md"):                       "base-content",
		filepath.Join(plan.BaseSourceDir, "config", "_default", "params.yaml"):                              "params:\n  source: base\n",
		filepath.Join(plan.BaseSourceDir, "data", "catalog.json"):                                           "{\"base\":true}",
		filepath.Join(plan.BaseSourceDir, "layouts", "_default", "list.html"):                               "base-list",
		filepath.Join(plan.BaseSourceDir, "assets", "base.js"):                                              "console.log('base')",
		filepath.Join(plan.BaseSourceDir, "i18n", "zh.toml"):                                                "[hello]\nother = \"base\"\n",
		filepath.Join(plan.BaseSourceDir, "static", "favicon.ico"):                                          "base-favicon",
		filepath.Join(plan.BaseSourceDir, "archetypes", "default.md"):                                       "---\ntitle: base\n---\n",
		filepath.Join(plan.BaseSourceDir, "themes", "active", "layouts", "single.html"):                     "base-single",
		filepath.Join(plan.OverlaySourceDir, "config", "_default", "module.yaml"):                           "module:\n  imports:\n    - path: active\n",
		filepath.Join(plan.OverlaySourceDir, "assets", "editor.js"):                                         "console.log('overlay')",
		filepath.Join(plan.OverlaySourceDir, "layouts", "custom.html"):                                      "overlay-layout",
		filepath.Join(plan.OverlaySourceDir, "static", "logo.svg"):                                          "overlay-static",
		filepath.Join(plan.OverlaySourceDir, "content", "posts", "hello", "index.md"):                       "overlay-content",
		filepath.Join(plan.RuntimeSourceDir, "themes", "cms-runtime", "layouts", "_default", "baseof.html"): "runtime-baseof",
		filepath.Join(plan.RuntimeSourceDir, "data", "cms", "auth.json"):                                    "{\"ok\":true}",
		filepath.Join(plan.RuntimeSourceDir, "data", "cms", "runtime.json"):                                 "{\"partial_chrome_langs\":[\"en\"]}",
		filepath.Join(plan.RuntimeSourceDir, "content", "posts", "stub", "index.md"):                        "runtime-content",
		filepath.Join(plan.RuntimeSourceDir, "i18n", "en.toml"):                                             "[hello]\nother = \"world\"\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	if err := ensureCMSRuntimeModuleImport(plan.OverlaySourceDir); err != nil {
		t.Fatalf("ensureCMSRuntimeModuleImport: %v", err)
	}

	if err := os.MkdirAll(plan.MaterializedDir, 0o755); err != nil {
		t.Fatalf("mkdir materialized: %v", err)
	}
	if err := materializeWorkspaceFromSources(plan); err != nil {
		t.Fatalf("materializeWorkspaceFromSources: %v", err)
	}

	for path, want := range map[string]string{
		filepath.Join(plan.MaterializedDir, "themes", "active", "layouts", "single.html"):                  "base-single",
		filepath.Join(plan.MaterializedDir, "content", "docs", "base-page", "index.md"):                    "base-content",
		filepath.Join(plan.MaterializedDir, "config", "_default", "params.yaml"):                           "params:\n  source: base\n",
		filepath.Join(plan.MaterializedDir, "data", "catalog.json"):                                        "{\"base\":true}",
		filepath.Join(plan.MaterializedDir, "layouts", "custom.html"):                                      "overlay-layout",
		filepath.Join(plan.MaterializedDir, "layouts", "_default", "list.html"):                            "base-list",
		filepath.Join(plan.MaterializedDir, "assets", "base.js"):                                           "console.log('base')",
		filepath.Join(plan.MaterializedDir, "assets", "editor.js"):                                         "console.log('overlay')",
		filepath.Join(plan.MaterializedDir, "static", "favicon.ico"):                                       "base-favicon",
		filepath.Join(plan.MaterializedDir, "static", "logo.svg"):                                          "overlay-static",
		filepath.Join(plan.MaterializedDir, "content", "posts", "hello", "index.md"):                       "overlay-content",
		filepath.Join(plan.MaterializedDir, "content", "posts", "stub", "index.md"):                        "runtime-content",
		filepath.Join(plan.MaterializedDir, "themes", "cms-runtime", "layouts", "_default", "baseof.html"): "runtime-baseof",
		filepath.Join(plan.MaterializedDir, "data", "cms", "auth.json"):                                    "{\"ok\":true}",
		filepath.Join(plan.MaterializedDir, "data", "cms", "runtime.json"):                                 "{\"partial_chrome_langs\":[\"en\"]}",
		filepath.Join(plan.MaterializedDir, "i18n", "en.toml"):                                             "[hello]\nother = \"world\"\n",
		filepath.Join(plan.MaterializedDir, "i18n", "zh.toml"):                                             "[hello]\nother = \"base\"\n",
		filepath.Join(plan.MaterializedDir, "archetypes", "default.md"):                                    "---\ntitle: base\n---\n",
	} {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if string(body) != want {
			t.Fatalf("%s = %q, want %q", path, string(body), want)
		}
	}

	moduleBody, err := os.ReadFile(filepath.Join(plan.MaterializedDir, "config", "_default", "module.yaml"))
	if err != nil {
		t.Fatalf("read materialized module.yaml: %v", err)
	}
	moduleText := string(moduleBody)
	if !strings.Contains(moduleText, "path: active") || !strings.Contains(moduleText, "path: cms-runtime") {
		t.Fatalf("materialized module.yaml missing expected imports:\n%s", moduleText)
	}
}

func TestMaterializeWorkspaceFromSourcesCopiesBaseRootFiles(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		BuildInputMode:   BuildInputModeOverlay,
		BaseSourceDir:    filepath.Join(root, "source", "base"),
		OverlaySourceDir: filepath.Join(root, "source", "overlay"),
		RuntimeSourceDir: filepath.Join(root, "source", "runtime"),
		MaterializedDir:  filepath.Join(root, "materialized"),
	}
	for _, dir := range []string{plan.BaseSourceDir, plan.OverlaySourceDir, plan.RuntimeSourceDir, plan.MaterializedDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(plan.BaseSourceDir, "config.toml"), []byte("baseURL = \"https://example.com/\"\n"), 0o644); err != nil {
		t.Fatalf("write root config: %v", err)
	}

	if err := materializeWorkspaceFromSources(plan); err != nil {
		t.Fatalf("materializeWorkspaceFromSources: %v", err)
	}

	body, err := os.ReadFile(filepath.Join(plan.MaterializedDir, "config.toml"))
	if err != nil {
		t.Fatalf("read materialized root file: %v", err)
	}
	if string(body) != "baseURL = \"https://example.com/\"\n" {
		t.Fatalf("unexpected materialized root file: %q", string(body))
	}
}

func TestMaterializeWorkspaceFromSourcesCopiesOverlayAndRuntimeRootFiles(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		BuildInputMode:   BuildInputModeOverlay,
		BaseSourceDir:    filepath.Join(root, "source", "base"),
		OverlaySourceDir: filepath.Join(root, "source", "overlay"),
		RuntimeSourceDir: filepath.Join(root, "source", "runtime"),
		MaterializedDir:  filepath.Join(root, "materialized"),
	}
	for _, dir := range []string{plan.BaseSourceDir, plan.OverlaySourceDir, plan.RuntimeSourceDir, plan.MaterializedDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(plan.BaseSourceDir, "go.mod"), []byte("module base.example/site\n"), 0o644); err != nil {
		t.Fatalf("write base go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(plan.OverlaySourceDir, "go.mod"), []byte("module overlay.example/site\n"), 0o644); err != nil {
		t.Fatalf("write overlay go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(plan.OverlaySourceDir, "package.json"), []byte("{\"name\":\"overlay\"}\n"), 0o644); err != nil {
		t.Fatalf("write overlay package.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(plan.RuntimeSourceDir, "package.json"), []byte("{\"name\":\"runtime\"}\n"), 0o644); err != nil {
		t.Fatalf("write runtime package.json: %v", err)
	}

	if err := materializeWorkspaceFromSources(plan); err != nil {
		t.Fatalf("materializeWorkspaceFromSources: %v", err)
	}

	goModBody, err := os.ReadFile(filepath.Join(plan.MaterializedDir, "go.mod"))
	if err != nil {
		t.Fatalf("read materialized go.mod: %v", err)
	}
	if string(goModBody) != "module overlay.example/site\n" {
		t.Fatalf("unexpected materialized go.mod: %q", string(goModBody))
	}

	packageBody, err := os.ReadFile(filepath.Join(plan.MaterializedDir, "package.json"))
	if err != nil {
		t.Fatalf("read materialized package.json: %v", err)
	}
	if string(packageBody) != "{\"name\":\"runtime\"}\n" {
		t.Fatalf("unexpected materialized package.json: %q", string(packageBody))
	}
}

func TestMaterializeWorkspaceFromSourcesAppliesOverlayContentDeletions(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		BuildInputMode:   BuildInputModeOverlay,
		BaseSourceDir:    filepath.Join(root, "source", "base"),
		OverlaySourceDir: filepath.Join(root, "source", "overlay"),
		RuntimeSourceDir: filepath.Join(root, "source", "runtime"),
		MaterializedDir:  filepath.Join(root, "materialized"),
	}
	for _, dir := range []string{
		filepath.Join(plan.BaseSourceDir, "content", "posts", "hello"),
		plan.OverlaySourceDir,
		plan.RuntimeSourceDir,
		plan.MaterializedDir,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	baseFile := filepath.Join(plan.BaseSourceDir, "content", "posts", "hello", "index.md")
	if err := os.WriteFile(baseFile, []byte("base-content"), 0o644); err != nil {
		t.Fatalf("write base content: %v", err)
	}
	manifestBody := `{"paths":["posts/hello/index.md"]}`
	if err := os.WriteFile(filepath.Join(plan.OverlaySourceDir, workspaceOverlayContentDeletionManifestName), []byte(manifestBody), 0o644); err != nil {
		t.Fatalf("write deletion manifest: %v", err)
	}

	if err := materializeWorkspaceFromSources(plan); err != nil {
		t.Fatalf("materializeWorkspaceFromSources: %v", err)
	}

	target := filepath.Join(plan.MaterializedDir, "content", "posts", "hello", "index.md")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("deleted inherited content should be absent, stat err=%v", err)
	}
}

func TestWorkspaceOwnsThemeResolutionForImportedSiteBaseConfig(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		WorkspaceMode: workspace.ModeImportedSite,
		BaseSourceDir: filepath.Join(root, "source", "base"),
	}
	if err := os.MkdirAll(plan.BaseSourceDir, 0o755); err != nil {
		t.Fatalf("mkdir base source: %v", err)
	}
	if err := os.WriteFile(filepath.Join(plan.BaseSourceDir, "config.toml"), []byte("baseURL = \"https://imported.example.com/\"\n"), 0o644); err != nil {
		t.Fatalf("write root config: %v", err)
	}

	if !workspaceOwnsThemeResolution(plan) {
		t.Fatalf("expected imported workspace with base root config to own theme resolution")
	}
}

func TestResetGeneratedRuntimeSourceClearsGeneratedDirs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	plan := &BuildWorkspacePlan{
		RuntimeSourceDir: filepath.Join(root, "source", "runtime"),
	}
	staleFiles := []string{
		filepath.Join(plan.RuntimeSourceDir, "content", "stale.md"),
		filepath.Join(plan.RuntimeSourceDir, "data", "cms", "runtime.json"),
		filepath.Join(plan.RuntimeSourceDir, "i18n", "en.toml"),
		filepath.Join(plan.RuntimeSourceDir, "layouts", "partials", "cms", "stale.html"),
		filepath.Join(plan.RuntimeSourceDir, "static", "_cms", "js", "stale.js"),
		filepath.Join(plan.RuntimeSourceDir, "themes", "cms-runtime", "theme.toml"),
	}
	for _, path := range staleFiles {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte("stale"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	if err := resetGeneratedRuntimeSource(plan); err != nil {
		t.Fatalf("resetGeneratedRuntimeSource: %v", err)
	}

	for _, path := range staleFiles {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s should be removed, got err=%v", path, err)
		}
	}
}

func TestValidateWorkspaceSourcePlanRequiresSourceDirsInOverlayMode(t *testing.T) {
	t.Parallel()

	err := validateWorkspaceSourcePlan(&BuildWorkspacePlan{
		BuildInputMode:  BuildInputModeOverlay,
		MaterializedDir: filepath.Join(t.TempDir(), "materialized"),
	})
	if err == nil {
		t.Fatalf("expected overlay mode source validation to fail")
	}
	if !strings.Contains(err.Error(), "workspace overlay build requires") {
		t.Fatalf("unexpected error: %v", err)
	}
}
