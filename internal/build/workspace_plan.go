package build

import (
	"fmt"
	"os"
	"path/filepath"
)

// BuildWorkspacePlan is the builder's resolved workspace layout for a single run.
// It makes the materialized Hugo input directory explicit while preserving the
// current legacy output locations during the transition.
type BuildWorkspacePlan struct {
	TenantID            uint64
	TenantSlug          string
	WorkspaceRevisionID *uint64
	BuildInputMode      string
	WorkspaceMode       string
	WorkspaceSourceType string

	WorkDir          string
	SourceDir        string
	BaseSourceDir    string
	OverlaySourceDir string
	RuntimeSourceDir string
	MaterializedDir  string
	HugoOutputDir    string
	FinalOutputDir   string
	ManifestDir      string
	UsesRevisionRoot bool
}

func (f *BuildFramework) resolveWorkspacePlan(req FrameworkBuildRequest) (*BuildWorkspacePlan, error) {
	plan := &BuildWorkspacePlan{
		TenantID:            req.TenantID,
		TenantSlug:          req.TenantSlug,
		WorkspaceRevisionID: req.WorkspaceRevisionID,
		BuildInputMode:      normalizeBuildInputMode(req.BuildInputMode),
		WorkspaceMode:       req.WorkspaceMode,
		WorkspaceSourceType: req.WorkspaceSourceType,
		WorkDir:             req.WorkDir,
		SourceDir:           filepath.Join(req.WorkDir, "workspace-source"),
		BaseSourceDir:       filepath.Join(req.WorkDir, "workspace-source", "base"),
		OverlaySourceDir:    filepath.Join(req.WorkDir, "workspace-source", "overlay"),
		RuntimeSourceDir:    filepath.Join(req.WorkDir, "workspace-source", "runtime"),
		MaterializedDir:     filepath.Join(req.WorkDir, "hugo-workspace"),
		HugoOutputDir:       filepath.Join(req.WorkDir, "hugo-output"),
		FinalOutputDir:      filepath.Join(req.WorkDir, "_output"),
		ManifestDir:         filepath.Join(req.WorkDir, "_output"),
	}

	if f.cfg.TenantFS != nil && req.TenantSlug != "" && req.WorkspaceRevisionID != nil && *req.WorkspaceRevisionID > 0 {
		if _, err := f.cfg.TenantFS.EnsureWorkspaceRevisionDirs(req.TenantSlug, *req.WorkspaceRevisionID); err != nil {
			return nil, fmt.Errorf("ensure workspace revision dirs: %w", err)
		}
		plan.SourceDir = f.cfg.TenantFS.WorkspaceSourceDir(req.TenantSlug, *req.WorkspaceRevisionID)
		plan.BaseSourceDir = filepath.Join(plan.SourceDir, "base")
		plan.OverlaySourceDir = filepath.Join(plan.SourceDir, "overlay")
		plan.RuntimeSourceDir = filepath.Join(plan.SourceDir, "runtime")
		plan.MaterializedDir = f.cfg.TenantFS.WorkspaceMaterializedDir(req.TenantSlug, *req.WorkspaceRevisionID)
		plan.ManifestDir = f.cfg.TenantFS.WorkspaceManifestDir(req.TenantSlug, *req.WorkspaceRevisionID)
		plan.UsesRevisionRoot = true
	}

	if !plan.UsesRevisionRoot {
		if err := resetWorkspaceDir(plan.SourceDir); err != nil {
			return nil, fmt.Errorf("reset workspace source: %w", err)
		}
	}
	if err := os.MkdirAll(plan.BaseSourceDir, 0o755); err != nil {
		return nil, fmt.Errorf("ensure base source dir: %w", err)
	}
	if err := os.MkdirAll(plan.OverlaySourceDir, 0o755); err != nil {
		return nil, fmt.Errorf("ensure overlay source dir: %w", err)
	}
	if err := os.MkdirAll(plan.RuntimeSourceDir, 0o755); err != nil {
		return nil, fmt.Errorf("ensure runtime source dir: %w", err)
	}
	if err := resetWorkspaceDir(plan.MaterializedDir); err != nil {
		return nil, fmt.Errorf("reset materialized workspace: %w", err)
	}
	if err := resetWorkspaceDir(plan.HugoOutputDir); err != nil {
		return nil, fmt.Errorf("reset hugo output: %w", err)
	}
	if err := resetWorkspaceDir(plan.FinalOutputDir); err != nil {
		return nil, fmt.Errorf("reset final output: %w", err)
	}
	if err := os.MkdirAll(plan.ManifestDir, 0o755); err != nil {
		return nil, fmt.Errorf("ensure manifest dir: %w", err)
	}

	return plan, nil
}

func normalizeBuildInputMode(mode string) string {
	if mode == "" {
		return BuildInputModeLegacy
	}
	return mode
}

func usesWorkspaceOverlayMode(plan *BuildWorkspacePlan) bool {
	if plan == nil {
		return false
	}
	return normalizeBuildInputMode(plan.BuildInputMode) == BuildInputModeOverlay
}

func resetWorkspaceDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}
