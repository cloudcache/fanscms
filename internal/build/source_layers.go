package build

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cms/internal/workspace"
)

type materializeCopyEntry struct {
	src string
	dst string
}

func syncBaseSourceFromTheme(plan *BuildWorkspacePlan, themeDir, themeName string) error {
	if plan == nil || themeDir == "" {
		return nil
	}
	info, err := os.Stat(themeDir)
	if err != nil || !info.IsDir() {
		return nil
	}

	dst := filepath.Join(plan.BaseSourceDir, "themes", "active")
	if err := resetWorkspaceDir(dst); err != nil {
		return err
	}
	if err := copyDirContents(themeDir, dst); err != nil {
		return err
	}

	meta := map[string]interface{}{
		"theme_name":         themeName,
		"mounted_theme_name": workspaceThemeName(themeName),
		"source_dir":         themeDir,
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(plan.BaseSourceDir, "theme.json"), data)
}

func resetGeneratedOverlaySource(plan *BuildWorkspacePlan) error {
	if plan == nil {
		return nil
	}
	for _, dir := range []string{
		filepath.Join(plan.OverlaySourceDir, "content"),
		filepath.Join(plan.OverlaySourceDir, "config"),
		filepath.Join(plan.OverlaySourceDir, "data"),
	} {
		if err := resetWorkspaceDir(dir); err != nil {
			return err
		}
	}
	return nil
}

func resetGeneratedRuntimeSource(plan *BuildWorkspacePlan) error {
	if plan == nil {
		return nil
	}
	for _, dir := range []string{
		filepath.Join(plan.RuntimeSourceDir, "content"),
		filepath.Join(plan.RuntimeSourceDir, "data"),
		filepath.Join(plan.RuntimeSourceDir, "i18n"),
		filepath.Join(plan.RuntimeSourceDir, "layouts"),
		filepath.Join(plan.RuntimeSourceDir, "static"),
		filepath.Join(plan.RuntimeSourceDir, "themes", "cms-runtime"),
	} {
		if err := resetWorkspaceDir(dir); err != nil {
			return err
		}
	}
	return nil
}

func materializeWorkspaceFromSources(plan *BuildWorkspacePlan) error {
	if plan == nil {
		return nil
	}
	if err := validateWorkspaceSourcePlan(plan); err != nil {
		return err
	}

	for _, entry := range materializeEntriesForPlan(plan) {
		info, err := os.Stat(entry.src)
		if err != nil || !info.IsDir() {
			continue
		}
		if err := copyDirContents(entry.src, entry.dst); err != nil {
			return err
		}
	}
	for _, srcRoot := range []string{plan.BaseSourceDir, plan.OverlaySourceDir, plan.RuntimeSourceDir} {
		if err := copyWorkspaceRootFiles(srcRoot, plan.MaterializedDir); err != nil {
			return err
		}
	}
	if err := applyOverlayContentDeletions(plan); err != nil {
		return err
	}
	return nil
}

func validateWorkspaceSourcePlan(plan *BuildWorkspacePlan) error {
	if plan == nil {
		return nil
	}
	if !usesWorkspaceOverlayMode(plan) {
		return nil
	}
	required := map[string]string{
		"base":         plan.BaseSourceDir,
		"overlay":      plan.OverlaySourceDir,
		"runtime":      plan.RuntimeSourceDir,
		"materialized": plan.MaterializedDir,
	}
	for name, path := range required {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("workspace overlay build requires %s source dir", name)
		}
	}
	return nil
}

func materializeEntriesForPlan(plan *BuildWorkspacePlan) []materializeCopyEntry {
	if plan == nil {
		return nil
	}
	return []materializeCopyEntry{
		// Base layer: full-site import and git-synced base source live here.
		{src: filepath.Join(plan.BaseSourceDir, "content"), dst: filepath.Join(plan.MaterializedDir, "content")},
		{src: filepath.Join(plan.BaseSourceDir, "config"), dst: filepath.Join(plan.MaterializedDir, "config")},
		{src: filepath.Join(plan.BaseSourceDir, "data"), dst: filepath.Join(plan.MaterializedDir, "data")},
		{src: filepath.Join(plan.BaseSourceDir, "layouts"), dst: filepath.Join(plan.MaterializedDir, "layouts")},
		{src: filepath.Join(plan.BaseSourceDir, "assets"), dst: filepath.Join(plan.MaterializedDir, "assets")},
		{src: filepath.Join(plan.BaseSourceDir, "i18n"), dst: filepath.Join(plan.MaterializedDir, "i18n")},
		{src: filepath.Join(plan.BaseSourceDir, "static"), dst: filepath.Join(plan.MaterializedDir, "static")},
		{src: filepath.Join(plan.BaseSourceDir, "archetypes"), dst: filepath.Join(plan.MaterializedDir, "archetypes")},
		{src: filepath.Join(plan.BaseSourceDir, "_vendor"), dst: filepath.Join(plan.MaterializedDir, "_vendor")},
		{src: filepath.Join(plan.BaseSourceDir, "node_modules"), dst: filepath.Join(plan.MaterializedDir, "node_modules")},
		{src: filepath.Join(plan.BaseSourceDir, "themes", "active"), dst: filepath.Join(plan.MaterializedDir, "themes", "active")},

		// Overlay layer: CMS-managed content/config/layout edits override base.
		{src: filepath.Join(plan.OverlaySourceDir, "content"), dst: filepath.Join(plan.MaterializedDir, "content")},
		{src: filepath.Join(plan.OverlaySourceDir, "config"), dst: filepath.Join(plan.MaterializedDir, "config")},
		{src: filepath.Join(plan.OverlaySourceDir, "data"), dst: filepath.Join(plan.MaterializedDir, "data")},
		{src: filepath.Join(plan.OverlaySourceDir, "layouts"), dst: filepath.Join(plan.MaterializedDir, "layouts")},
		{src: filepath.Join(plan.OverlaySourceDir, "assets"), dst: filepath.Join(plan.MaterializedDir, "assets")},
		{src: filepath.Join(plan.OverlaySourceDir, "i18n"), dst: filepath.Join(plan.MaterializedDir, "i18n")},
		{src: filepath.Join(plan.OverlaySourceDir, "static"), dst: filepath.Join(plan.MaterializedDir, "static")},
		{src: filepath.Join(plan.OverlaySourceDir, "archetypes"), dst: filepath.Join(plan.MaterializedDir, "archetypes")},
		{src: filepath.Join(plan.OverlaySourceDir, "_vendor"), dst: filepath.Join(plan.MaterializedDir, "_vendor")},
		{src: filepath.Join(plan.OverlaySourceDir, "node_modules"), dst: filepath.Join(plan.MaterializedDir, "node_modules")},

		// Runtime layer: explicit platform takeover capability, lowest template priority via cms-runtime.
		{src: filepath.Join(plan.RuntimeSourceDir, "content"), dst: filepath.Join(plan.MaterializedDir, "content")},
		{src: filepath.Join(plan.RuntimeSourceDir, "data"), dst: filepath.Join(plan.MaterializedDir, "data")},
		{src: filepath.Join(plan.RuntimeSourceDir, "i18n"), dst: filepath.Join(plan.MaterializedDir, "i18n")},
		{src: filepath.Join(plan.RuntimeSourceDir, "layouts"), dst: filepath.Join(plan.MaterializedDir, "layouts")},
		{src: filepath.Join(plan.RuntimeSourceDir, "static"), dst: filepath.Join(plan.MaterializedDir, "static")},
		{src: filepath.Join(plan.RuntimeSourceDir, "themes", "cms-runtime"), dst: filepath.Join(plan.MaterializedDir, "themes", "cms-runtime")},
	}
}

func copyWorkspaceRootFiles(srcRoot, dstRoot string) error {
	srcRoot = strings.TrimSpace(srcRoot)
	dstRoot = strings.TrimSpace(dstRoot)
	if srcRoot == "" || dstRoot == "" {
		return nil
	}
	entries, err := os.ReadDir(srcRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		src := filepath.Join(srcRoot, entry.Name())
		dst := filepath.Join(dstRoot, entry.Name())
		body, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := writeFile(dst, body); err != nil {
			return err
		}
	}
	return nil
}

func workspaceHasRootConfigFile(root string) bool {
	root = strings.TrimSpace(root)
	if root == "" {
		return false
	}
	for _, name := range []string{"config.toml", "config.yaml", "config.yml", "config.json"} {
		info, err := os.Stat(filepath.Join(root, name))
		if err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func workspaceOwnsThemeResolution(plan *BuildWorkspacePlan) bool {
	if plan == nil {
		return false
	}
	if strings.TrimSpace(plan.WorkspaceMode) != workspace.ModeImportedSite {
		return false
	}
	if workspaceHasRootConfigFile(plan.BaseSourceDir) {
		return true
	}
	for _, rel := range []string{"config", "themes", "layouts"} {
		if dirHasAnyFiles(filepath.Join(plan.BaseSourceDir, rel)) {
			return true
		}
	}
	return false
}

func applyOverlayContentDeletions(plan *BuildWorkspacePlan) error {
	if plan == nil {
		return nil
	}
	manifestPath := filepath.Join(plan.OverlaySourceDir, workspaceOverlayContentDeletionManifestName)
	body, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var manifest workspaceOverlayContentDeletionManifest
	if err := json.Unmarshal(body, &manifest); err != nil {
		return err
	}
	contentRoot := filepath.Join(plan.MaterializedDir, "content")
	for _, rel := range manifest.Paths {
		normalized := normalizeWorkspaceOverlayDeletionPath(rel)
		if normalized == "" {
			continue
		}
		targetPath := filepath.Join(contentRoot, filepath.FromSlash(normalized))
		if !pathWithinRoot(contentRoot, targetPath) {
			continue
		}
		if err := os.Remove(targetPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		pruneMaterializedEmptyDirs(filepath.Dir(targetPath), contentRoot)
	}
	return nil
}

func pruneMaterializedEmptyDirs(dir, stop string) {
	stop = filepath.Clean(stop)
	for dir != "" {
		cleaned := filepath.Clean(dir)
		if cleaned == stop || len(cleaned) < len(stop) || !strings.HasPrefix(cleaned, stop) {
			return
		}
		entries, err := os.ReadDir(cleaned)
		if err != nil || len(entries) > 0 {
			return
		}
		_ = os.Remove(cleaned)
		parent := filepath.Dir(cleaned)
		if parent == cleaned {
			return
		}
		dir = parent
	}
}

type workspaceOverlayContentDeletionManifest struct {
	Paths []string `json:"paths"`
}

const workspaceOverlayContentDeletionManifestName = ".cms-content-deletions.json"

func normalizeWorkspaceOverlayDeletionPath(path string) string {
	path = filepath.ToSlash(strings.TrimSpace(path))
	path = strings.TrimPrefix(path, "content/")
	path = strings.TrimPrefix(path, "/")
	path = filepath.ToSlash(filepath.Clean(path))
	if path == "" || path == "." || path == ".." || strings.HasPrefix(path, "../") || strings.HasPrefix(path, "/") || filepath.IsAbs(path) {
		return ""
	}
	return path
}

func pathWithinRoot(root, target string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
