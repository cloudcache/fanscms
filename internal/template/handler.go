package template

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"cms/internal/workspace"
	"cms/pkg/middleware"
	"cms/pkg/response"
	"cms/pkg/tenantfs"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var errSiteLockedWorkspace = errors.New("site locked workspace")

type workspaceTemplateContext struct {
	tenantID            uint64
	slug                string
	themeMode           string
	themeName           string
	revisionID          uint64
	parentRevisionID    *uint64
	overlayLayoutsDir   string
	fallbackLayoutsDirs []string
}

type editorContextPayload struct {
	Scope            string  `json:"scope"`
	TenantID         uint64  `json:"tenant_id,omitempty"`
	TenantSlug       string  `json:"tenant_slug,omitempty"`
	ThemeMode        string  `json:"theme_mode"`
	ThemeName        string  `json:"theme_name"`
	RevisionID       uint64  `json:"revision_id,omitempty"`
	ParentRevisionID *uint64 `json:"parent_revision_id,omitempty"`
	EditorTarget     string  `json:"editor_target"`
}

// ThemeHandler exposes admin API endpoints for theme management.
type ThemeHandler struct {
	manager   *ThemeManager
	themesDir string   // platform themes root directory (same as manager.themesDir)
	db        *gorm.DB // for querying marketplace themes
	tenantFS  *tenantfs.Manager
	workspace *workspace.Service
}

// NewThemeHandler creates a ThemeHandler backed by the given ThemeManager.
// themesDir is the platform themes root (e.g. ./themes).
func NewThemeHandler(manager *ThemeManager, themesDir string, db *gorm.DB, tfs *tenantfs.Manager, ws *workspace.Service) *ThemeHandler {
	return &ThemeHandler{manager: manager, themesDir: themesDir, db: db, tenantFS: tfs, workspace: ws}
}

// RegisterRoutes mounts theme/template endpoints on the supplied admin router group.
//
//	GET    /themes              — list all themes
//	PUT    /themes/active       — switch active theme
//	POST   /themes/upload       — upload a new theme zip
//	DELETE /themes/:dir_name    — delete a platform theme by directory name
//	GET    /templates/*path     — read a template file
//	PUT    /templates/*path     — save a template file
func (h *ThemeHandler) RegisterRoutes(admin *gin.RouterGroup) {
	// These routes read and WRITE platform/tenant template and data files (template
	// writes are effectively code execution in the Hugo render path). The shared
	// adminGroup only enforces authentication, so gate this whole block at admin+.
	// Use a child group so the guard does not leak onto other handlers sharing adminGroup.
	g := admin.Group("")
	g.Use(middleware.RequireRole("admin"))

	g.GET("/themes", h.ListThemes)
	g.PUT("/themes/active", h.SetActiveTheme)
	g.POST("/themes/upload", middleware.LimitUploadBody(), h.UploadTheme)
	g.DELETE("/themes/:dir_name", h.DeleteTheme)
	g.GET("/template-context", h.AdminTemplateContext)
	g.GET("/templates/*path", h.ReadTemplate)
	g.PUT("/templates/*path", h.WriteTemplate)
	g.GET("/data-context", h.AdminDataContext)
	g.GET("/data-tree", h.AdminDataTree)
	g.GET("/data-files/*path", h.AdminReadDataFile)
	g.PUT("/data-files/*path", h.AdminWriteDataFile)

	// Admin: manage any tenant's templates
	g.GET("/tenants/:id/template-context", h.AdminTenantTemplateContext)
	g.GET("/tenants/:id/template-tree", h.AdminTenantTemplateTree)
	g.GET("/tenants/:id/templates/*path", h.AdminReadTenantTemplate)
	g.PUT("/tenants/:id/templates/*path", h.AdminWriteTenantTemplate)
	g.GET("/tenants/:id/data-context", h.AdminTenantDataContext)
	g.GET("/tenants/:id/data-tree", h.AdminTenantDataTree)
	g.GET("/tenants/:id/data-files/*path", h.AdminReadTenantDataFile)
	g.PUT("/tenants/:id/data-files/*path", h.AdminWriteTenantDataFile)
}

func (h *ThemeHandler) RegisterCreatorRoutes(creator *gin.RouterGroup) {
	creator.GET("/template-context", h.CreatorTemplateContext)
	creator.GET("/template-tree", h.CreatorTemplateTree)
	creator.GET("/templates/*path", h.CreatorReadTemplate)
	creator.PUT("/templates/*path", h.CreatorWriteTemplate)
	creator.GET("/data-context", h.CreatorDataContext)
	creator.GET("/data-tree", h.CreatorDataTree)
	creator.GET("/data-files/*path", h.CreatorReadDataFile)
	creator.PUT("/data-files/*path", h.CreatorWriteDataFile)
}

// ListThemes returns all themes: filesystem platform themes + database marketplace themes.
func (h *ThemeHandler) ListThemes(c *gin.Context) {
	// 1. Filesystem platform themes
	fsThemes, err := h.manager.ListThemes()
	if err != nil {
		response.InternalError(c, "failed to list themes: "+err.Error())
		return
	}

	active := h.manager.active

	type themeItem struct {
		ThemeConfig
		Active   bool    `json:"active"`
		Source   string  `json:"source"` // "platform" or "marketplace"
		MarketID *uint64 `json:"market_id,omitempty"`
		Status   string  `json:"status,omitempty"`
		Pricing  string  `json:"pricing,omitempty"`
		Installs int64   `json:"installs"`
	}

	// Build a set of filesystem theme dir names to avoid duplicates when the
	// same theme is represented both on the filesystem (source:"platform") and
	// in the marketplace DB (source:"marketplace").  The filesystem copy takes
	// precedence because it reflects the installed/live state.
	fsDirNames := make(map[string]struct{}, len(fsThemes))
	items := make([]themeItem, 0, len(fsThemes)+10)
	for _, t := range fsThemes {
		fsDirNames[t.DirName] = struct{}{}
		items = append(items, themeItem{
			ThemeConfig: t,
			Active:      t.DirName == active, // compare dir name, not display name
			Source:      "platform",
		})
	}

	// 2. Marketplace themes from database — skip those already listed as platform themes.
	if h.db != nil {
		type mpRow struct {
			ID          uint64 `json:"id"`
			Name        string `json:"name"`
			Slug        string `json:"slug"`
			Version     string `json:"version"`
			Description string `json:"description"`
			Author      string `json:"author"`
			Pricing     string `json:"pricing"`
			Status      string `json:"status"`
			Installs    int64  `json:"install_count"`
		}
		var mpThemes []mpRow
		h.db.Raw(`SELECT id, name, slug, version, COALESCE(description,'') AS description,
			COALESCE(author_name,'') AS author, pricing, status,
			(SELECT COUNT(*) FROM theme_installations ti WHERE ti.theme_id = tm.id AND ti.uninstalled_at IS NULL) AS install_count
			FROM theme_marketplace tm ORDER BY name`).Scan(&mpThemes)

		for _, mp := range mpThemes {
			// Skip themes whose slug matches a filesystem theme already in the list.
			// Admin-uploaded themes land on both the filesystem and the marketplace
			// table — deduplicate by keeping the filesystem (platform) entry only.
			if _, exists := fsDirNames[mp.Slug]; exists {
				continue
			}
			mpID := mp.ID
			items = append(items, themeItem{
				ThemeConfig: ThemeConfig{
					DirName:     mp.Slug, // marketplace themes use slug as dir_name
					Name:        mp.Name,
					Version:     mp.Version,
					Description: mp.Description,
					Author:      mp.Author,
				},
				Source:   "marketplace",
				MarketID: &mpID,
				Status:   mp.Status,
				Pricing:  mp.Pricing,
				Installs: mp.Installs,
			})
		}
	}

	response.Success(c, items)
}

// SetActiveTheme switches the active theme.  Body: {"theme": "my-theme"}
func (h *ThemeHandler) SetActiveTheme(c *gin.Context) {
	var body struct {
		Theme string `json:"theme" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "missing theme name")
		return
	}

	if err := h.manager.SetActiveTheme(body.Theme); err != nil {
		response.Error(c, http.StatusNotFound, 40402, err.Error())
		return
	}

	cfg, _ := h.manager.GetActiveTheme()
	response.Success(c, cfg)
}

// UploadTheme handles POST /admin/themes/upload
// Accepts a multipart zip file. The dir_name is derived from the zip filename
// (strip the .zip extension). The zip must contain a top-level theme descriptor:
// theme.toml (Hugo community themes), theme.yaml, or theme.yml.
func (h *ThemeHandler) UploadTheme(c *gin.Context) {
	if h.themesDir == "" {
		response.InternalError(c, "themes directory not configured")
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "上传文件缺失或格式错误: "+err.Error())
		return
	}
	defer file.Close()

	if !strings.HasSuffix(strings.ToLower(header.Filename), ".zip") {
		response.BadRequest(c, "仅支持 .zip 格式的主题包")
		return
	}

	// Derive dir_name from filename: strip .zip, sanitize
	rawName := strings.TrimSuffix(header.Filename, filepath.Ext(header.Filename))
	dirName := sanitizeThemeDirName(rawName)
	if dirName == "" {
		response.BadRequest(c, "无法从文件名推导主题目录名称，请重命名 zip 文件后重试")
		return
	}

	// Save zip to a temp file so we can use archive/zip
	tmp, err := os.CreateTemp("", "theme-upload-*.zip")
	if err != nil {
		response.InternalError(c, "创建临时文件失败")
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	if _, err := io.Copy(tmp, file); err != nil {
		response.InternalError(c, "保存上传文件失败")
		return
	}
	tmp.Close()

	// Extract and validate
	if err := extractThemeZip(tmp.Name(), dirName, h.themesDir); err != nil {
		response.BadRequest(c, "主题包解压失败: "+err.Error())
		return
	}

	// Reload theme config using the multi-format loader so theme.toml themes
	// are also correctly parsed and returned to the caller.
	themeDir := filepath.Join(h.themesDir, dirName)
	tc, err := loadThemeDescriptor(themeDir)
	if err != nil {
		// This should not happen — extractThemeZip already verified a descriptor exists.
		tc = &ThemeConfig{}
	}
	tc.DirName = dirName
	if tc.Name == "" {
		tc.Name = dirName
	}

	// Detect engine from the theme directory structure.
	// source_format was dropped in migration 023 — do NOT include it in the upsert.
	detectedEngine := DetectThemeEngine(themeDir)

	// Upsert a theme_marketplace record so the uploaded theme is immediately
	// visible in the marketplace and can be installed by creators.
	// Conflict on slug: update metadata + mark as published.
	if h.db != nil {
		now := time.Now()
		desc := tc.Description
		upsertErr := h.db.Table("theme_marketplace").Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "slug"}},
			DoUpdates: clause.Assignments(map[string]interface{}{
				"name":         tc.Name,
				"description":  desc,
				"version":      tc.Version,
				"author_name":  tc.Author,
				"engine_type":  detectedEngine,
				"package_path": themeDir,
				"status":       "published",
				"published_at": now,
				"updated_at":   now,
			}),
		}).Create(map[string]interface{}{
			"uuid":         uuid.New().String(),
			"name":         tc.Name,
			"slug":         dirName,
			"description":  desc,
			"version":      tc.Version,
			"author_name":  tc.Author,
			"engine_type":  detectedEngine,
			"category":     "blog",
			"pricing":      "free",
			"package_path": themeDir,
			"status":       "published",
			"published_at": now,
			"created_at":   now,
			"updated_at":   now,
		}).Error
		if upsertErr != nil {
			// Surface the error — theme files are extracted but creator won't see the
			// theme in the marketplace until this is fixed.
			log.Printf("[template] ERROR: failed to upsert marketplace record for theme %q: %v", dirName, upsertErr)
			response.InternalError(c, "主题文件已解压，但写入主题市场记录失败: "+upsertErr.Error())
			return
		}
	}

	response.Success(c, tc)
}

// DeleteTheme handles DELETE /admin/themes/:dir_name
// Removes a platform theme directory. Refuses if it is the currently active theme.
func (h *ThemeHandler) DeleteTheme(c *gin.Context) {
	dirName := c.Param("dir_name")
	if dirName == "" || strings.Contains(dirName, "..") || strings.ContainsAny(dirName, "/\\") {
		response.BadRequest(c, "无效的主题目录名称")
		return
	}

	// Prevent deleting the active theme
	if dirName == h.manager.active {
		response.BadRequest(c, "无法删除当前激活的主题，请先切换到其他主题")
		return
	}

	themePath := filepath.Join(h.themesDir, dirName)
	// Verify it's actually a theme directory (must contain a theme descriptor).
	if _, err := findThemeDescriptorPath(themePath); err != nil {
		response.NotFound(c, "主题不存在: "+dirName)
		return
	}

	if err := os.RemoveAll(themePath); err != nil {
		response.InternalError(c, "删除主题失败: "+err.Error())
		return
	}

	// Remove the corresponding marketplace record if it exists.
	if h.db != nil {
		h.db.Table("theme_marketplace").Where("slug = ?", dirName).Delete(nil)
	}

	response.Success(c, gin.H{"dir_name": dirName, "deleted": true})
}

// themeDescriptorNames is the ordered list of recognised theme descriptor filenames.
// theme.toml is listed first because most Hugo community themes use it.
var themeDescriptorNames = []string{"theme.toml", "theme.yaml", "theme.yml"}

// isThemeDescriptor reports whether name is a recognised theme descriptor filename.
func isThemeDescriptor(name string) bool {
	for _, d := range themeDescriptorNames {
		if name == d {
			return true
		}
	}
	return false
}

// extractThemeZip extracts a theme zip into {themesDir}/{dirName}/.
// Validates that the zip root contains a theme descriptor (theme.toml, theme.yaml,
// or theme.yml) before extracting.  Handles the common case where packaging tools
// wrap all files inside a top-level directory inside the zip.
func extractThemeZip(zipPath, dirName, themesDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("无法打开 zip 文件: %w", err)
	}
	defer r.Close()

	// Detect optional top-level directory prefix in the zip.
	// GitHub's "Download ZIP" button, for example, wraps everything under
	// "<repo>-<branch>/" — we strip that prefix transparently.
	prefix := ""
	for _, f := range r.File {
		parts := strings.SplitN(filepath.ToSlash(f.Name), "/", 2)
		if len(parts) == 2 && isThemeDescriptor(parts[1]) {
			prefix = parts[0] + "/"
			break
		}
		if isThemeDescriptor(f.Name) {
			break // descriptor at zip root, no prefix to strip
		}
	}

	// Confirm a theme descriptor exists after stripping the prefix.
	hasDescriptor := false
	for _, f := range r.File {
		name := strings.TrimPrefix(filepath.ToSlash(f.Name), prefix)
		if isThemeDescriptor(name) {
			hasDescriptor = true
			break
		}
	}
	if !hasDescriptor {
		return fmt.Errorf("zip 包中未找到主题描述文件（theme.toml / theme.yaml / theme.yml），请确认这是一个有效的主题包")
	}

	dst := filepath.Join(themesDir, dirName)
	// Remove the existing directory first so that files deleted from the new
	// version are not left behind as stale orphans.  We write into a temporary
	// sibling directory and rename atomically to avoid a window where the theme
	// is absent while files are being extracted.
	tmpDst := dst + ".tmp-upload"
	os.RemoveAll(tmpDst) // clean up any leftover from a previous failed upload
	if err := os.MkdirAll(tmpDst, 0o755); err != nil {
		return err
	}

	const (
		maxThemeEntries           = 5000
		maxThemeFileUncompressed  = 20 << 20  // 20 MiB per file
		maxThemeTotalUncompressed = 150 << 20 // 150 MiB total
	)
	if len(r.File) > maxThemeEntries {
		return fmt.Errorf("主题包文件数量过多（%d）", len(r.File))
	}
	var totalUncompressed uint64
	for _, f := range r.File {
		rel := strings.TrimPrefix(filepath.ToSlash(f.Name), prefix)
		if rel == "" || strings.Contains(rel, "..") {
			continue
		}
		// Reject symlink entries and oversized/zip-bomb payloads.
		if f.FileInfo().Mode()&os.ModeSymlink != 0 {
			continue
		}
		if f.UncompressedSize64 > maxThemeFileUncompressed {
			return fmt.Errorf("主题包内文件过大: %s", f.Name)
		}
		totalUncompressed += f.UncompressedSize64
		if totalUncompressed > maxThemeTotalUncompressed {
			return fmt.Errorf("主题包解压后总体积过大（疑似压缩炸弹）")
		}

		target := filepath.Join(tmpDst, filepath.FromSlash(rel))
		// Security: ensure target stays within tmpDst
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), filepath.Clean(tmpDst)+string(os.PathSeparator)) {
			continue
		}

		if f.FileInfo().IsDir() {
			os.MkdirAll(target, f.Mode())
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			os.RemoveAll(tmpDst)
			return err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			os.RemoveAll(tmpDst)
			return err
		}
		rc, err := f.Open()
		if err != nil {
			out.Close()
			os.RemoveAll(tmpDst)
			return err
		}
		_, copyErr := io.Copy(out, rc)
		rc.Close()
		out.Close()
		if copyErr != nil {
			os.RemoveAll(tmpDst)
			return copyErr
		}
	}

	// Replace the old theme directory without a window where it is absent: move the
	// old one aside first, then rename the new one in, then delete the backup. A
	// concurrent build resolving the theme dir therefore never sees a missing theme.
	backup := fmt.Sprintf("%s.old-%d", dst, time.Now().UnixNano())
	hadOld := false
	if _, statErr := os.Stat(dst); statErr == nil {
		if err := os.Rename(dst, backup); err != nil {
			os.RemoveAll(tmpDst)
			return fmt.Errorf("无法备份旧主题目录: %w", err)
		}
		hadOld = true
	}
	if err := os.Rename(tmpDst, dst); err != nil {
		os.RemoveAll(tmpDst)
		if hadOld {
			_ = os.Rename(backup, dst)
		}
		return fmt.Errorf("无法替换主题目录: %w", err)
	}
	if hadOld {
		_ = os.RemoveAll(backup)
	}
	return nil
}

// sanitizeThemeDirName converts a raw filename stem into a safe directory name:
// lowercase, spaces→hyphens, only alphanumeric and hyphens.
func sanitizeThemeDirName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prevHyphen := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevHyphen = false
		case r == '-' || r == '_' || r == ' ':
			if !prevHyphen {
				b.WriteRune('-')
				prevHyphen = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// ReadTemplate reads a template file from the active theme. The path is relative
// to the theme's layouts directory, e.g. GET /admin/templates/_default/single.html
func (h *ThemeHandler) ReadTemplate(c *gin.Context) {
	relPath := c.Param("path")
	relPath = strings.TrimPrefix(relPath, "/")

	if relPath == "" {
		response.BadRequest(c, "template path required")
		return
	}

	absPath := filepath.Join(h.manager.GetLayoutsPath(), relPath)
	// Prevent directory traversal
	if !strings.HasPrefix(filepath.Clean(absPath), filepath.Clean(h.manager.GetLayoutsPath())) {
		response.Forbidden(c, "invalid template path")
		return
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		response.NotFound(c, "template not found: "+relPath)
		return
	}

	response.Success(c, gin.H{
		"path":    relPath,
		"content": string(data),
	})
}

// WriteTemplate saves a template file to the active theme's layouts directory.
// Body: {"content": "<template source>"}
func (h *ThemeHandler) WriteTemplate(c *gin.Context) {
	relPath := c.Param("path")
	relPath = strings.TrimPrefix(relPath, "/")

	if relPath == "" {
		response.BadRequest(c, "template path required")
		return
	}

	absPath := filepath.Join(h.manager.GetLayoutsPath(), relPath)
	if !strings.HasPrefix(filepath.Clean(absPath), filepath.Clean(h.manager.GetLayoutsPath())) {
		response.Forbidden(c, "invalid template path")
		return
	}

	var body struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "missing content")
		return
	}

	// Ensure parent directory exists
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		response.InternalError(c, "failed to create directory")
		return
	}

	if err := os.WriteFile(absPath, []byte(body.Content), 0o644); err != nil {
		response.InternalError(c, "failed to write template")
		return
	}

	response.Success(c, gin.H{"path": relPath})
}

func (h *ThemeHandler) AdminTemplateContext(c *gin.Context) {
	activeTheme := strings.TrimSpace(h.manager.active)
	if activeTheme == "" {
		activeTheme = "default"
	}
	response.Success(c, editorContextPayload{
		Scope:        "platform",
		ThemeMode:    "platform",
		ThemeName:    activeTheme,
		EditorTarget: "platform theme workspace source",
	})
}

func (h *ThemeHandler) AdminDataContext(c *gin.Context) {
	activeTheme := strings.TrimSpace(h.manager.active)
	if activeTheme == "" {
		activeTheme = "default"
	}
	response.Success(c, editorContextPayload{
		Scope:        "platform",
		ThemeMode:    "platform",
		ThemeName:    activeTheme,
		EditorTarget: "platform theme data",
	})
}

func (h *ThemeHandler) AdminDataTree(c *gin.Context) {
	dataDir := filepath.Join(h.manager.GetThemePath(), "data")
	files, err := collectWorkspaceFiles(dataDir)
	if err != nil {
		response.InternalError(c, "failed to list data files")
		return
	}
	response.Success(c, files)
}

func (h *ThemeHandler) AdminReadDataFile(c *gin.Context) {
	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "data path required")
		return
	}
	dataDir := filepath.Join(h.manager.GetThemePath(), "data")
	data, err := readWorkspaceFile(relPath, dataDir)
	if err != nil {
		response.NotFound(c, "data file not found: "+relPath)
		return
	}
	response.Success(c, gin.H{"path": relPath, "content": string(data)})
}

func (h *ThemeHandler) AdminWriteDataFile(c *gin.Context) {
	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "data path required")
		return
	}
	var body struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "missing content")
		return
	}
	dataDir := filepath.Join(h.manager.GetThemePath(), "data")
	if err := writeWorkspaceFile(dataDir, relPath, body.Content); err != nil {
		response.InternalError(c, "failed to write data file")
		return
	}
	response.Success(c, gin.H{"path": relPath})
}

// ─────────────────────────── Admin: Tenant Template Editing ───────────────────────────

// resolveTenantInfo looks up the tenant identified by the :id URL param and returns
// its slug and active theme name.  It writes an error response and returns ok=false
// on any failure so callers can return immediately.
func (h *ThemeHandler) resolveTenantInfo(c *gin.Context) (slug, themeName string, ok bool) {
	tenantID := c.Param("id")
	if tenantID == "" {
		response.BadRequest(c, "missing tenant id")
		return "", "", false
	}
	if h.db == nil {
		response.InternalError(c, "database not available")
		return "", "", false
	}

	var result struct {
		ThemeName string
		Slug      string
	}
	err := h.db.Raw(`
		SELECT t.slug, COALESCE(tc.theme_name, 'default') AS theme_name
		FROM tenants t
		LEFT JOIN tenant_theme_config tc ON tc.tenant_id = t.id
		WHERE t.id = ? AND t.deleted_at IS NULL`, tenantID).Scan(&result).Error
	if err != nil || result.Slug == "" {
		response.NotFound(c, "tenant not found")
		return "", "", false
	}
	if result.ThemeName == "" {
		result.ThemeName = "default"
	}
	return result.Slug, result.ThemeName, true
}

type tenantEditorBinding struct {
	TenantID  uint64 `gorm:"column:tenant_id"`
	Slug      string `gorm:"column:slug"`
	ThemeMode string `gorm:"column:theme_mode"`
	ThemeName string `gorm:"column:theme_name"`
}

func (h *ThemeHandler) resolveTenantEditorBinding(c *gin.Context) (*tenantEditorBinding, bool) {
	tenantID := c.Param("id")
	if tenantID == "" {
		response.BadRequest(c, "missing tenant id")
		return nil, false
	}
	if h.db == nil {
		response.InternalError(c, "database not available")
		return nil, false
	}
	var row tenantEditorBinding
	err := h.db.Raw(`
		SELECT t.id AS tenant_id,
		       t.slug,
		       COALESCE(tc.theme_mode, 'platform') AS theme_mode,
		       COALESCE(tc.theme_name, 'default') AS theme_name
		FROM tenants t
		LEFT JOIN tenant_theme_config tc ON tc.tenant_id = t.id
		WHERE t.id = ? AND t.deleted_at IS NULL
		LIMIT 1`, tenantID).Scan(&row).Error
	if err != nil || row.TenantID == 0 || row.Slug == "" {
		response.NotFound(c, "tenant not found")
		return nil, false
	}
	if row.ThemeMode == "" {
		row.ThemeMode = "platform"
	}
	if row.ThemeName == "" {
		row.ThemeName = "default"
	}
	return &row, true
}

// resolveTenantThemeDir looks up the tenant's active theme and returns its layouts path.
// Uses tenantFS to resolve per-tenant theme directory with fallback to platform base.
// Suitable for READ operations only — use resolveTenantInfo + CoW for WRITE operations.
func (h *ThemeHandler) resolveTenantThemeDir(c *gin.Context) (layoutsDir string, ok bool) {
	slug, themeName, ok := h.resolveTenantInfo(c)
	if !ok {
		return "", false
	}

	// Use tenantFS: resolves to tenant's own copy if installed, else platform base
	if h.tenantFS != nil {
		layoutsDir = h.tenantFS.LayoutsPath(slug, themeName)
	} else {
		layoutsDir = filepath.Join(h.manager.GetThemesDir(), themeName, "layouts")
	}
	if _, err := os.Stat(layoutsDir); os.IsNotExist(err) {
		response.NotFound(c, "tenant theme directory not found: "+themeName)
		return "", false
	}
	return layoutsDir, true
}

// AdminTenantTemplateTree returns the template file tree for a specific tenant's active theme.
func (h *ThemeHandler) AdminTenantTemplateTree(c *gin.Context) {
	row, ok := h.resolveTenantEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, row.TenantID, row.Slug, row.ThemeMode, row.ThemeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	files, err := collectTemplateFiles(ctx.overlayLayoutsDir, ctx.fallbackLayoutsDirs...)
	if err != nil {
		response.InternalError(c, "failed to list template files")
		return
	}
	response.Success(c, files)
}

func (h *ThemeHandler) AdminTenantTemplateContext(c *gin.Context) {
	row, ok := h.resolveTenantEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, row.TenantID, row.Slug, row.ThemeMode, row.ThemeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	response.Success(c, editorContextPayload{
		Scope:            "tenant",
		TenantID:         row.TenantID,
		TenantSlug:       row.Slug,
		ThemeMode:        row.ThemeMode,
		ThemeName:        row.ThemeName,
		RevisionID:       ctx.revisionID,
		ParentRevisionID: ctx.parentRevisionID,
		EditorTarget:     "workspace overlay",
	})
}

// AdminReadTenantTemplate reads a template file from a specific tenant's active theme.
func (h *ThemeHandler) AdminReadTenantTemplate(c *gin.Context) {
	row, ok := h.resolveTenantEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, row.TenantID, row.Slug, row.ThemeMode, row.ThemeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}

	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "template path required")
		return
	}

	data, err := readWorkspaceTemplateFile(relPath, ctx.overlayLayoutsDir, ctx.fallbackLayoutsDirs...)
	if err != nil {
		response.NotFound(c, "template not found: "+relPath)
		return
	}

	response.Success(c, gin.H{
		"path":    relPath,
		"content": string(data),
	})
}

// AdminWriteTenantTemplate writes a template file for a specific tenant's active theme.
//
// Copy-on-Write: if the tenant does not yet have their own copy of the theme,
// it is copied from the platform themes directory before the write.  This prevents
// admin edits from accidentally mutating the shared platform theme and affecting
// all other tenants.
func (h *ThemeHandler) AdminWriteTenantTemplate(c *gin.Context) {
	row, ok := h.resolveTenantEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}

	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "template path required")
		return
	}

	var body struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "missing content")
		return
	}

	ctx, err := h.ensureWorkspaceTemplateContext(c, row.TenantID, row.Slug, row.ThemeMode, row.ThemeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	if err := writeWorkspaceTemplateFile(ctx.overlayLayoutsDir, relPath, body.Content); err != nil {
		response.InternalError(c, "failed to write template")
		return
	}

	response.Success(c, gin.H{"path": relPath})
}

func (h *ThemeHandler) AdminTenantDataContext(c *gin.Context) {
	row, ok := h.resolveTenantEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, row.TenantID, row.Slug, row.ThemeMode, row.ThemeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	response.Success(c, editorContextPayload{
		Scope:            "tenant",
		TenantID:         row.TenantID,
		TenantSlug:       row.Slug,
		ThemeMode:        row.ThemeMode,
		ThemeName:        row.ThemeName,
		RevisionID:       ctx.revisionID,
		ParentRevisionID: ctx.parentRevisionID,
		EditorTarget:     "workspace data overlay",
	})
}

func (h *ThemeHandler) AdminTenantDataTree(c *gin.Context) {
	row, ok := h.resolveTenantEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, row.TenantID, row.Slug, row.ThemeMode, row.ThemeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	files, err := collectWorkspaceFiles(
		filepath.Join(h.tenantFS.WorkspaceSourceDir(row.Slug, ctx.revisionID), "overlay", "data"),
		buildWorkspaceDataFallbacks(h.tenantFS, row.Slug, row.ThemeName, ctx.revisionID, ctx.parentRevisionID)...,
	)
	if err != nil {
		response.InternalError(c, "failed to list data files")
		return
	}
	response.Success(c, files)
}

func (h *ThemeHandler) AdminReadTenantDataFile(c *gin.Context) {
	row, ok := h.resolveTenantEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, row.TenantID, row.Slug, row.ThemeMode, row.ThemeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "data path required")
		return
	}
	overlayDir := filepath.Join(h.tenantFS.WorkspaceSourceDir(row.Slug, ctx.revisionID), "overlay", "data")
	data, err := readWorkspaceFile(relPath, overlayDir, buildWorkspaceDataFallbacks(h.tenantFS, row.Slug, row.ThemeName, ctx.revisionID, ctx.parentRevisionID)...)
	if err != nil {
		response.NotFound(c, "data file not found: "+relPath)
		return
	}
	response.Success(c, gin.H{"path": relPath, "content": string(data)})
}

func (h *ThemeHandler) AdminWriteTenantDataFile(c *gin.Context) {
	row, ok := h.resolveTenantEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "data path required")
		return
	}
	var body struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "missing content")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, row.TenantID, row.Slug, row.ThemeMode, row.ThemeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	overlayDir := filepath.Join(h.tenantFS.WorkspaceSourceDir(row.Slug, ctx.revisionID), "overlay", "data")
	if err := writeWorkspaceFile(overlayDir, relPath, body.Content); err != nil {
		response.InternalError(c, "failed to write data file")
		return
	}
	response.Success(c, gin.H{"path": relPath})
}

func (h *ThemeHandler) CreatorTemplateTree(c *gin.Context) {
	tenantID, slug, themeMode, themeName, ok := h.resolveCreatorEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, tenantID, slug, themeMode, themeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	files, err := collectTemplateFiles(ctx.overlayLayoutsDir, ctx.fallbackLayoutsDirs...)
	if err != nil {
		response.InternalError(c, "failed to list template files")
		return
	}
	response.Success(c, files)
}

func (h *ThemeHandler) CreatorTemplateContext(c *gin.Context) {
	tenantID, slug, themeMode, themeName, ok := h.resolveCreatorEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, tenantID, slug, themeMode, themeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	response.Success(c, editorContextPayload{
		Scope:            "tenant",
		TenantID:         tenantID,
		TenantSlug:       slug,
		ThemeMode:        themeMode,
		ThemeName:        themeName,
		RevisionID:       ctx.revisionID,
		ParentRevisionID: ctx.parentRevisionID,
		EditorTarget:     "workspace overlay",
	})
}

func (h *ThemeHandler) CreatorReadTemplate(c *gin.Context) {
	tenantID, slug, themeMode, themeName, ok := h.resolveCreatorEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, tenantID, slug, themeMode, themeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "template path required")
		return
	}
	data, err := readWorkspaceTemplateFile(relPath, ctx.overlayLayoutsDir, ctx.fallbackLayoutsDirs...)
	if err != nil {
		response.NotFound(c, "template not found: "+relPath)
		return
	}
	response.Success(c, gin.H{"path": relPath, "content": string(data)})
}

func (h *ThemeHandler) CreatorWriteTemplate(c *gin.Context) {
	tenantID, slug, themeMode, themeName, ok := h.resolveCreatorEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "template path required")
		return
	}
	var body struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "missing content")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, tenantID, slug, themeMode, themeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	if err := writeWorkspaceTemplateFile(ctx.overlayLayoutsDir, relPath, body.Content); err != nil {
		response.InternalError(c, "failed to write template")
		return
	}
	response.Success(c, gin.H{"path": relPath})
}

func (h *ThemeHandler) CreatorDataContext(c *gin.Context) {
	tenantID, slug, themeMode, themeName, ok := h.resolveCreatorEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, tenantID, slug, themeMode, themeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	response.Success(c, editorContextPayload{
		Scope:            "tenant",
		TenantID:         tenantID,
		TenantSlug:       slug,
		ThemeMode:        themeMode,
		ThemeName:        themeName,
		RevisionID:       ctx.revisionID,
		ParentRevisionID: ctx.parentRevisionID,
		EditorTarget:     "workspace data overlay",
	})
}

func (h *ThemeHandler) CreatorDataTree(c *gin.Context) {
	tenantID, slug, themeMode, themeName, ok := h.resolveCreatorEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, tenantID, slug, themeMode, themeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	files, err := collectWorkspaceFiles(
		filepath.Join(h.tenantFS.WorkspaceSourceDir(slug, ctx.revisionID), "overlay", "data"),
		buildWorkspaceDataFallbacks(h.tenantFS, slug, themeName, ctx.revisionID, ctx.parentRevisionID)...,
	)
	if err != nil {
		response.InternalError(c, "failed to list data files")
		return
	}
	response.Success(c, files)
}

func (h *ThemeHandler) CreatorReadDataFile(c *gin.Context) {
	tenantID, slug, themeMode, themeName, ok := h.resolveCreatorEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, tenantID, slug, themeMode, themeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "data path required")
		return
	}
	overlayDir := filepath.Join(h.tenantFS.WorkspaceSourceDir(slug, ctx.revisionID), "overlay", "data")
	data, err := readWorkspaceFile(relPath, overlayDir, buildWorkspaceDataFallbacks(h.tenantFS, slug, themeName, ctx.revisionID, ctx.parentRevisionID)...)
	if err != nil {
		response.NotFound(c, "data file not found: "+relPath)
		return
	}
	response.Success(c, gin.H{"path": relPath, "content": string(data)})
}

func (h *ThemeHandler) CreatorWriteDataFile(c *gin.Context) {
	tenantID, slug, themeMode, themeName, ok := h.resolveCreatorEditorBinding(c)
	if !ok {
		return
	}
	editorID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return
	}
	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "data path required")
		return
	}
	var body struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "missing content")
		return
	}
	ctx, err := h.ensureWorkspaceTemplateContext(c, tenantID, slug, themeMode, themeName, editorID)
	if err != nil {
		h.respondTemplateContextError(c, err)
		return
	}
	overlayDir := filepath.Join(h.tenantFS.WorkspaceSourceDir(slug, ctx.revisionID), "overlay", "data")
	if err := writeWorkspaceFile(overlayDir, relPath, body.Content); err != nil {
		response.InternalError(c, "failed to write data file")
		return
	}
	response.Success(c, gin.H{"path": relPath})
}

func parseUint64(raw string) uint64 {
	v, _ := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	return v
}

func (h *ThemeHandler) resolveCreatorTenantInfo(c *gin.Context) (tenantID uint64, slug, themeName string, ok bool) {
	tenantID, slug, _, themeName, ok = h.resolveCreatorEditorBinding(c)
	return tenantID, slug, themeName, ok
}

func (h *ThemeHandler) resolveCreatorEditorBinding(c *gin.Context) (tenantID uint64, slug, themeMode, themeName string, ok bool) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		response.Unauthorized(c, "未认证")
		return 0, "", "", "", false
	}
	if h.db == nil {
		response.InternalError(c, "database not available")
		return 0, "", "", "", false
	}
	var result struct {
		TenantID  uint64 `gorm:"column:tenant_id"`
		Slug      string `gorm:"column:slug"`
		ThemeMode string `gorm:"column:theme_mode"`
		ThemeName string `gorm:"column:theme_name"`
	}
	err := h.db.Raw(`
		SELECT t.id AS tenant_id, t.slug,
		       COALESCE(tc.theme_mode, 'platform') AS theme_mode,
		       COALESCE(tc.theme_name, 'default') AS theme_name
		FROM tenants t
		LEFT JOIN tenant_theme_config tc ON tc.tenant_id = t.id
		WHERE t.creator_id = ? AND t.deleted_at IS NULL
		ORDER BY t.id ASC
		LIMIT 1`, userID).Scan(&result).Error
	if err != nil || result.TenantID == 0 || result.Slug == "" {
		response.NotFound(c, "tenant not found")
		return 0, "", "", "", false
	}
	if result.ThemeMode == "" {
		result.ThemeMode = "platform"
	}
	if result.ThemeName == "" {
		result.ThemeName = "default"
	}
	return result.TenantID, result.Slug, result.ThemeMode, result.ThemeName, true
}

func (h *ThemeHandler) ensureWorkspaceTemplateContext(c *gin.Context, tenantID uint64, slug, themeMode, themeName string, editorID uint64) (*workspaceTemplateContext, error) {
	if h.workspace == nil || h.tenantFS == nil {
		return nil, fmt.Errorf("workspace template editing unavailable")
	}
	profile, err := h.workspace.LoadWorkspaceCapabilityProfile(c.Request.Context(), tenantID)
	if err != nil {
		return nil, err
	}
	if profile != nil && !profile.AllowsPlatformContentEditing() {
		return nil, errSiteLockedWorkspace
	}
	_, rev, err := h.workspace.CreateDraftRevisionForTenant(c.Request.Context(), tenantID, workspace.RevisionSourceEditor, &editorID)
	if err != nil {
		return nil, err
	}
	if rev == nil || rev.ID == 0 {
		return nil, fmt.Errorf("workspace revision unavailable")
	}
	if _, err := h.tenantFS.EnsureWorkspaceRevisionDirs(slug, rev.ID); err != nil {
		return nil, err
	}
	ctx := &workspaceTemplateContext{
		tenantID:          tenantID,
		slug:              slug,
		themeMode:         themeMode,
		themeName:         themeName,
		revisionID:        rev.ID,
		parentRevisionID:  rev.ParentRevisionID,
		overlayLayoutsDir: filepath.Join(h.tenantFS.WorkspaceSourceDir(slug, rev.ID), "overlay", "layouts"),
	}
	fallbacks := []string{}
	if rev.ParentRevisionID != nil && *rev.ParentRevisionID > 0 {
		parentRoot := h.tenantFS.WorkspaceSourceDir(slug, *rev.ParentRevisionID)
		fallbacks = append(fallbacks,
			filepath.Join(parentRoot, "overlay", "layouts"),
			filepath.Join(parentRoot, "base", "layouts"),
		)
	}
	if themeName != "" {
		fallbacks = append(fallbacks, h.tenantFS.LayoutsPath(slug, themeName))
	}
	ctx.fallbackLayoutsDirs = uniqueExistingDirs(fallbacks)
	return ctx, nil
}

func (h *ThemeHandler) respondTemplateContextError(c *gin.Context, err error) {
	switch {
	case err == nil:
		return
	case errors.Is(err, errSiteLockedWorkspace):
		response.Forbidden(c, "当前导入站点为 site-locked workspace，仅允许预览、构建和发布")
	default:
		response.InternalError(c, "failed to prepare workspace template context: "+err.Error())
	}
}

func collectTemplateFiles(overlayDir string, fallbacks ...string) ([]string, error) {
	return collectWorkspaceFiles(overlayDir, fallbacks...)
}

func collectWorkspaceFiles(overlayDir string, fallbacks ...string) ([]string, error) {
	seen := map[string]struct{}{}
	ordered := []string{}
	allDirs := append([]string{overlayDir}, fallbacks...)
	for _, root := range allDirs {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if _, ok := seen[rel]; ok {
				return nil
			}
			seen[rel] = struct{}{}
			ordered = append(ordered, rel)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(ordered)
	return ordered, nil
}

func readWorkspaceTemplateFile(relPath string, overlayDir string, fallbacks ...string) ([]byte, error) {
	return readWorkspaceFile(relPath, overlayDir, fallbacks...)
}

func readWorkspaceFile(relPath string, overlayDir string, fallbacks ...string) ([]byte, error) {
	relPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(relPath), "/"))
	if relPath == "" {
		return nil, os.ErrNotExist
	}
	for _, root := range append([]string{overlayDir}, fallbacks...) {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		absPath := filepath.Join(root, filepath.FromSlash(relPath))
		if !strings.HasPrefix(filepath.Clean(absPath), filepath.Clean(root)) {
			return nil, os.ErrPermission
		}
		data, err := os.ReadFile(absPath)
		if err == nil {
			return data, nil
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return nil, os.ErrNotExist
}

func writeWorkspaceTemplateFile(overlayLayoutsDir, relPath, content string) error {
	return writeWorkspaceFile(overlayLayoutsDir, relPath, content)
}

func writeWorkspaceFile(overlayLayoutsDir, relPath, content string) error {
	overlayLayoutsDir = strings.TrimSpace(overlayLayoutsDir)
	relPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(relPath), "/"))
	if overlayLayoutsDir == "" || relPath == "" {
		return fmt.Errorf("path required")
	}
	absPath := filepath.Join(overlayLayoutsDir, filepath.FromSlash(relPath))
	if !strings.HasPrefix(filepath.Clean(absPath), filepath.Clean(overlayLayoutsDir)) {
		return fmt.Errorf("invalid template path")
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(absPath, []byte(content), 0o644)
}

func buildWorkspaceDataFallbacks(fs *tenantfs.Manager, slug, themeName string, revisionID uint64, parentRevisionID *uint64) []string {
	fallbacks := make([]string, 0, 3)
	if parentRevisionID != nil && *parentRevisionID > 0 {
		parentRoot := fs.WorkspaceSourceDir(slug, *parentRevisionID)
		fallbacks = append(fallbacks,
			filepath.Join(parentRoot, "overlay", "data"),
			filepath.Join(parentRoot, "base", "data"),
		)
	}
	if themeName != "" {
		fallbacks = append(fallbacks, filepath.Join(fs.ThemeDir(slug, themeName), "data"))
	}
	return uniqueExistingDirs(fallbacks)
}

func uniqueExistingDirs(paths []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(paths))
	for _, root := range paths {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		if _, ok := seen[root]; ok {
			continue
		}
		seen[root] = struct{}{}
		out = append(out, root)
	}
	return out
}
