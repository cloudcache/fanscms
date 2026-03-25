package template

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// ThemeHandler exposes admin API endpoints for theme management.
type ThemeHandler struct {
	manager *ThemeManager
}

// NewThemeHandler creates a ThemeHandler backed by the given ThemeManager.
func NewThemeHandler(manager *ThemeManager) *ThemeHandler {
	return &ThemeHandler{manager: manager}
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
}

// ListThemes returns every discovered theme.
func (h *ThemeHandler) ListThemes(c *gin.Context) {
	themes, err := h.manager.ListThemes()
	if err != nil {
		response.InternalError(c, "failed to list themes: "+err.Error())
		return
	}

	active := h.manager.active
	type themeItem struct {
		ThemeConfig
		Active bool `json:"active"`
	}

	items := make([]themeItem, 0, len(themes))
	for _, t := range themes {
		items = append(items, themeItem{
			ThemeConfig: t,
			Active:      strings.EqualFold(t.Name, active) || strings.EqualFold(t.Name, filepath.Base(h.manager.GetThemePath())),
		})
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

// suppress unused import
var _ = io.Discard
