package admin

import (
	"net/http"
	"time"

	"cms/pkg/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// DashboardStats holds the data for the admin dashboard.
type DashboardStats struct {
	TotalUsers    int64                    `json:"total_users"`
	TotalContents int64                    `json:"total_contents"`
	TotalComments int64                    `json:"total_comments"`
	TotalOrders   int64                    `json:"total_orders"`
	RecentContents []map[string]interface{} `json:"recent_contents"`
	RecentComments []map[string]interface{} `json:"recent_comments"`
}

// AdminHandler holds admin-level endpoints.
type AdminHandler struct {
	db *gorm.DB
}

// NewAdminHandler creates a new AdminHandler.
func NewAdminHandler(db *gorm.DB) *AdminHandler {
	return &AdminHandler{db: db}
}

// RegisterRoutes registers admin dashboard routes.
func (h *AdminHandler) RegisterRoutes(admin *gin.RouterGroup) {
	admin.GET("/dashboard", middleware.RequireRole("admin"), h.GetDashboard)
}

// GetDashboard returns aggregated stats for the admin dashboard.
func (h *AdminHandler) GetDashboard(c *gin.Context) {
	var stats DashboardStats

	// Count users
	h.db.Table("users").Count(&stats.TotalUsers)

	// Count contents
	h.db.Table("contents").Count(&stats.TotalContents)

	// Count pending comments
	h.db.Table("comments").Where("status = ?", "pending").Count(&stats.TotalComments)

	// Count orders
	h.db.Table("orders").Count(&stats.TotalOrders)

	// Recent published contents (last 5)
	h.db.Table("contents").
		Select("contents.id, contents.uuid, contents.title, contents.slug, contents.status, contents.published_at, contents.created_at, users.display_name as author_display_name").
		Joins("LEFT JOIN users ON users.id = contents.author_id").
		Order("contents.created_at DESC").
		Limit(5).
		Find(&stats.RecentContents)

	// Recent pending comments (last 5)
	h.db.Table("comments").
		Select("comments.id, comments.body, comments.status, comments.guest_name, comments.created_at, users.display_name as author_display_name").
		Joins("LEFT JOIN users ON users.id = comments.user_id").
		Where("comments.status = ?", "pending").
		Order("comments.created_at DESC").
		Limit(5).
		Find(&stats.RecentComments)

	// Format the response to match frontend expectations
	recentContents := make([]map[string]interface{}, 0, len(stats.RecentContents))
	for _, rc := range stats.RecentContents {
		item := map[string]interface{}{
			"id":           rc["id"],
			"uuid":         rc["uuid"],
			"title":        rc["title"],
			"slug":         rc["slug"],
			"status":       rc["status"],
			"published_at": rc["published_at"],
			"created_at":   rc["created_at"],
			"author": map[string]interface{}{
				"display_name": rc["author_display_name"],
			},
		}
		recentContents = append(recentContents, item)
	}

	recentComments := make([]map[string]interface{}, 0, len(stats.RecentComments))
	for _, rc := range stats.RecentComments {
		createdAt := ""
		if t, ok := rc["created_at"].(time.Time); ok {
			createdAt = t.Format(time.RFC3339)
		}
		item := map[string]interface{}{
			"id":         rc["id"],
			"body":       rc["body"],
			"status":     rc["status"],
			"guest_name": rc["guest_name"],
			"created_at": createdAt,
			"author": map[string]interface{}{
				"display_name": rc["author_display_name"],
			},
		}
		recentComments = append(recentComments, item)
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "ok",
		"data": gin.H{
			"total_users":     stats.TotalUsers,
			"total_contents":  stats.TotalContents,
			"total_comments":  stats.TotalComments,
			"total_orders":    stats.TotalOrders,
			"recent_contents": recentContents,
			"recent_comments": recentComments,
		},
	})
}
