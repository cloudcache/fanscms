package template

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"cms/pkg/response"
	"cms/pkg/tenantfs"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ThemeHandler exposes admin API endpoints for theme management.
type ThemeHandler struct {
	manager  *ThemeManager
	db       *gorm.DB // for querying marketplace themes
	tenantFS *tenantfs.Manager
}

// NewThemeHandler creates a ThemeHandler backed by the given ThemeManager.
func NewThemeHandler(manager *ThemeManager, db *gorm.DB, tfs *tenantfs.Manager) *ThemeHandler {
	return &ThemeHandler{manager: manager, db: db, tenantFS: tfs}
}

// RegisterRoutes mounts theme/template endpoints on the supplied admin router group.
//
//	GET  /themes          — list all themes
//	PUT  /themes/active   — switch active theme
//	GET  /templates/*path — read a template file
//	PUT  /templates/*path — save a template file
func (h *ThemeHandler) RegisterRoutes(admin *gin.RouterGroup) {
	admin.GET("/themes", h.ListThemes)
	admin.PUT("/themes/active", h.SetActiveTheme)
	admin.GET("/templates/*path", h.ReadTemplate)
	admin.PUT("/templates/*path", h.WriteTemplate)

	// Admin: manage any tenant's templates
	admin.GET("/tenants/:id/template-tree", h.AdminTenantTemplateTree)
	admin.GET("/tenants/:id/templates/*path", h.AdminReadTenantTemplate)
	admin.PUT("/tenants/:id/templates/*path", h.AdminWriteTenantTemplate)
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
		Active     bool    `json:"active"`
		Source     string  `json:"source"`      // "platform" or "marketplace"
		MarketID   *uint64 `json:"market_id,omitempty"`
		Status     string  `json:"status,omitempty"`
		Pricing    string  `json:"pricing,omitempty"`
		EngineType string  `json:"engine_type,omitempty"`
		Installs   int64   `json:"installs"`
	}

	items := make([]themeItem, 0, len(fsThemes)+10)
	for _, t := range fsThemes {
		items = append(items, themeItem{
			ThemeConfig: t,
			Active:      strings.EqualFold(t.Name, active) || strings.EqualFold(t.Name, filepath.Base(h.manager.GetThemePath())),
			Source:      "platform",
		})
	}

	// 2. Marketplace themes from database
	if h.db != nil {
		type mpRow struct {
			ID          uint64 `json:"id"`
			Name        string `json:"name"`
			Slug        string `json:"slug"`
			Version     string `json:"version"`
			Description string `json:"description"`
			Author      string `json:"author"`
			EngineType  string `json:"engine_type"`
			Pricing     string `json:"pricing"`
			Status      string `json:"status"`
			Installs    int64  `json:"install_count"`
		}
		var mpThemes []mpRow
		h.db.Raw(`SELECT id, name, slug, version, COALESCE(description,'') AS description,
			COALESCE(author,'') AS author, engine_type, pricing, status,
			(SELECT COUNT(*) FROM theme_installations ti WHERE ti.theme_id = tm.id AND ti.uninstalled_at IS NULL) AS install_count
			FROM theme_marketplace tm ORDER BY name`).Scan(&mpThemes)

		for _, mp := range mpThemes {
			items = append(items, themeItem{
				ThemeConfig: ThemeConfig{
					Name:        mp.Name,
					Version:     mp.Version,
					Description: mp.Description,
					Author:      mp.Author,
				},
				Source:     "marketplace",
				MarketID:   &mp.ID,
				Status:     mp.Status,
				Pricing:    mp.Pricing,
				EngineType: mp.EngineType,
				Installs:   mp.Installs,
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

// ─────────────────────────── Admin: Tenant Template Editing ───────────────────────────

// resolveTenantThemeDir looks up the tenant's active theme and returns its layouts path.
// Uses tenantFS to resolve per-tenant theme directory with fallback to platform base.
func (h *ThemeHandler) resolveTenantThemeDir(c *gin.Context) (layoutsDir string, ok bool) {
	tenantID := c.Param("id")
	if tenantID == "" {
		response.BadRequest(c, "missing tenant id")
		return "", false
	}
	if h.db == nil {
		response.InternalError(c, "database not available")
		return "", false
	}

	var result struct {
		ThemeName string
		Slug      string
	}
	err := h.db.Raw("SELECT theme_name, slug FROM tenants WHERE id = ? AND deleted_at IS NULL", tenantID).Scan(&result).Error
	if err != nil || result.Slug == "" {
		response.NotFound(c, "tenant not found")
		return "", false
	}
	if result.ThemeName == "" {
		result.ThemeName = "default"
	}

	// Use tenantFS: resolves to tenant's own copy if installed, else platform base
	if h.tenantFS != nil {
		layoutsDir = h.tenantFS.LayoutsPath(result.Slug, result.ThemeName)
	} else {
		layoutsDir = filepath.Join(h.manager.GetThemesDir(), result.ThemeName, "layouts")
	}
	if _, err := os.Stat(layoutsDir); os.IsNotExist(err) {
		response.NotFound(c, "tenant theme directory not found: "+result.ThemeName)
		return "", false
	}
	return layoutsDir, true
}

// AdminTenantTemplateTree returns the template file tree for a specific tenant's active theme.
func (h *ThemeHandler) AdminTenantTemplateTree(c *gin.Context) {
	layoutsDir, ok := h.resolveTenantThemeDir(c)
	if !ok {
		return
	}

	var files []string
	err := filepath.Walk(layoutsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(layoutsDir, path)
		files = append(files, rel)
		return nil
	})
	if err != nil {
		response.InternalError(c, "failed to list template files")
		return
	}
	response.Success(c, files)
}

// AdminReadTenantTemplate reads a template file from a specific tenant's active theme.
func (h *ThemeHandler) AdminReadTenantTemplate(c *gin.Context) {
	layoutsDir, ok := h.resolveTenantThemeDir(c)
	if !ok {
		return
	}

	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "template path required")
		return
	}

	absPath := filepath.Join(layoutsDir, relPath)
	if !strings.HasPrefix(filepath.Clean(absPath), filepath.Clean(layoutsDir)) {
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

// AdminWriteTenantTemplate writes a template file for a specific tenant's active theme.
func (h *ThemeHandler) AdminWriteTenantTemplate(c *gin.Context) {
	layoutsDir, ok := h.resolveTenantThemeDir(c)
	if !ok {
		return
	}

	relPath := strings.TrimPrefix(c.Param("path"), "/")
	if relPath == "" {
		response.BadRequest(c, "template path required")
		return
	}

	absPath := filepath.Join(layoutsDir, relPath)
	if !strings.HasPrefix(filepath.Clean(absPath), filepath.Clean(layoutsDir)) {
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

// suppress unused import
var _ = io.Discard
