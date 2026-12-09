package build

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cms/internal/render"
	"cms/pkg/tenantfs"
)

type stubPlugin struct {
	name string
	body string
}

func (p stubPlugin) Name() string    { return p.name }
func (p stubPlugin) Available() bool { return true }
func (p stubPlugin) Build(ctx PluginBuildContext) (*PluginBuildResult, error) {
	if err := os.MkdirAll(ctx.OutputDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(ctx.OutputDir, "index.html"), []byte(p.body), 0o644); err != nil {
		return nil, err
	}
	return &PluginBuildResult{PagesBuilt: 1}, nil
}

func TestShouldRunLegacyPostProcess(t *testing.T) {
	t.Parallel()

	if !shouldRunLegacyPostProcess(nil) {
		t.Fatalf("nil plan should default to legacy postprocess")
	}
	if !shouldRunLegacyPostProcess(&BuildWorkspacePlan{BuildInputMode: BuildInputModeLegacy}) {
		t.Fatalf("legacy build should run postprocess")
	}
	if shouldRunLegacyPostProcess(&BuildWorkspacePlan{BuildInputMode: BuildInputModeOverlay}) {
		t.Fatalf("workspace overlay build should skip legacy postprocess")
	}
}

func TestFrameworkRunSkipsLegacyPostProcessForWorkspaceOverlay(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	manager := tenantfs.NewManager(filepath.Join(root, "tenants"), filepath.Join(root, "themes"))
	contentBase := filepath.Join(root, "content-files")
	if err := os.MkdirAll(contentBase, 0o755); err != nil {
		t.Fatalf("mkdir content base: %v", err)
	}
	revisionID := uint64(12)
	framework := NewBuildFramework(FrameworkConfig{
		ContentBase: contentBase,
		TenantFS:    manager,
		Plugins: []BuildPlugin{
			stubPlugin{name: "stub", body: "<html lang=\"zh\"><body><nav>main</nav><footer>foot</footer></body></html>"},
		},
	})

	result, err := framework.Run(FrameworkBuildRequest{
		WorkDir:             filepath.Join(root, "work-overlay"),
		TenantID:            2,
		TenantSlug:          "alice",
		WorkspaceRevisionID: &revisionID,
		BuildInputMode:      BuildInputModeOverlay,
		TenantCfg: &render.TenantBuildConfig{
			TenantID: 2,
			Slug:     "alice",
			Name:     "Alice",
			Language: "zh",
			SiteURL:  "https://alice.example.com",
		},
		PlatformData: PlatformData{PlatformURL: "https://platform.example.com"},
		Ctx:          context.Background(),
		Timeout:      5 * time.Second,
	})
	if err != nil {
		t.Fatalf("framework run overlay: %v", err)
	}

	body, err := os.ReadFile(filepath.Join(result.OutputDir, "public", "index.html"))
	if err != nil {
		t.Fatalf("read overlay output: %v", err)
	}
	html := string(body)
	if strings.Contains(html, "cms-auth-bar") || strings.Contains(html, "cms-credit") || strings.Contains(html, "bootstrap.min.css") {
		t.Fatalf("workspace_overlay should not receive legacy postprocess injection: %s", html)
	}
}

func TestFrameworkRunKeepsLegacyPostProcessForDBExportLegacy(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	contentBase := filepath.Join(root, "content-files")
	if err := os.MkdirAll(contentBase, 0o755); err != nil {
		t.Fatalf("mkdir content base: %v", err)
	}
	framework := NewBuildFramework(FrameworkConfig{
		ContentBase: contentBase,
		Plugins: []BuildPlugin{
			stubPlugin{name: "stub", body: "<html lang=\"zh\"><head></head><body><nav>main</nav><footer>foot</footer></body></html>"},
		},
	})

	result, err := framework.Run(FrameworkBuildRequest{
		WorkDir:        filepath.Join(root, "work-legacy"),
		TenantID:       3,
		TenantSlug:     "legacy",
		BuildInputMode: BuildInputModeLegacy,
		TenantCfg: &render.TenantBuildConfig{
			TenantID: 3,
			Slug:     "legacy",
			Name:     "Legacy",
			Language: "zh",
			SiteURL:  "https://legacy.example.com",
		},
		PlatformData: PlatformData{PlatformURL: "https://platform.example.com"},
		Ctx:          context.Background(),
		Timeout:      5 * time.Second,
	})
	if err != nil {
		t.Fatalf("framework run legacy: %v", err)
	}

	body, err := os.ReadFile(filepath.Join(result.OutputDir, "public", "index.html"))
	if err != nil {
		t.Fatalf("read legacy output: %v", err)
	}
	html := string(body)
	if strings.Contains(html, "cms-auth-bar") {
		t.Fatalf("legacy build should not inject auth bar anymore: %s", html)
	}
	if strings.Contains(html, "cms-credit") {
		t.Fatalf("legacy build should not inject fallback credit anymore: %s", html)
	}
	if !strings.Contains(html, "bootstrap.min.css") {
		t.Fatalf("legacy build should keep css framework injection: %s", html)
	}
}
