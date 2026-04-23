package install

import (
	"net/http"

	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler serves the install wizard API.
type Handler struct {
	initSQLPath string // path to migrations/init.sql
	configPath  string // path to write config/config.yaml
}

// NewHandler creates an install Handler.
func NewHandler(initSQLPath, configPath string) *Handler {
	return &Handler{initSQLPath: initSQLPath, configPath: configPath}
}

// RegisterRoutes mounts install endpoints on the given router group.
// These routes are only registered when the system is NOT yet installed.
func (h *Handler) RegisterRoutes(r *gin.Engine) {
	grp := r.Group("/api/install")
	{
		grp.GET("/status", h.Status)
		grp.POST("/test-db", h.TestDB)
		grp.POST("/run", h.Run)
	}
}

// Status handles GET /api/install/status.
// Returns whether the system is already installed.
func (h *Handler) Status(c *gin.Context) {
	response.Success(c, gin.H{"installed": IsInstalled()})
}

// TestDB handles POST /api/install/test-db.
// Validates DB connection parameters before running the full install.
func (h *Handler) TestDB(c *gin.Context) {
	var params DBParams
	if err := c.ShouldBindJSON(&params); err != nil {
		response.BadRequest(c, "参数格式无效: "+err.Error())
		return
	}
	if params.Port == 0 {
		params.Port = 3306
	}

	if err := TestDB(params); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    40001,
			"message": err.Error(),
			"ok":      false,
		})
		return
	}
	response.Success(c, gin.H{"ok": true, "message": "数据库连接成功"})
}

// Run handles POST /api/install/run.
// Runs the full install: schema, admin user, config, lock file.
func (h *Handler) Run(c *gin.Context) {
	if IsInstalled() {
		c.JSON(http.StatusConflict, gin.H{
			"code":    40901,
			"message": "系统已经完成安装，无法重复执行",
		})
		return
	}

	var req InstallRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数格式无效: "+err.Error())
		return
	}

	if err := RunInstall(req, h.initSQLPath, h.configPath); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"code":    42201,
			"message": err.Error(),
		})
		return
	}

	response.Success(c, gin.H{
		"message": "安装成功！请重启服务以加载新配置。",
	})
}
