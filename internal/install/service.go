package install

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cms/internal/migrate"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const lockFile = "data/.installed"

// IsInstalled returns true when the lock file exists.
func IsInstalled() bool {
	_, err := os.Stat(lockFile)
	return err == nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Request / Response types
// ─────────────────────────────────────────────────────────────────────────────

// DBParams holds database connection parameters from the wizard.
type DBParams struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	DBName   string `json:"db_name"`
}

func (p DBParams) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		p.User, p.Password, p.Host, p.Port, p.DBName)
}

// StorageParams holds storage configuration.
type StorageParams struct {
	Driver string `json:"driver"` // "local" | "s3"
	// local
	BasePath string `json:"base_path"`
	// s3
	Bucket    string `json:"bucket"`
	Region    string `json:"region"`
	Endpoint  string `json:"endpoint"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
}

// SiteParams holds site/platform configuration.
type SiteParams struct {
	PlatformDomain string `json:"platform_domain"` // e.g. "example.com"
	BaseURL        string `json:"base_url"`        // e.g. "https://example.com"
	ContentPath    string `json:"content_path"`    // default "./content-files"
	Port           int    `json:"port"`            // default 8080
}

// AdminParams holds the initial admin user to create.
type AdminParams struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// InstallRequest bundles all wizard steps for a single install call.
type InstallRequest struct {
	DB      DBParams      `json:"db"`
	Storage StorageParams `json:"storage"`
	Site    SiteParams    `json:"site"`
	Admin   AdminParams   `json:"admin"`
}

// ─────────────────────────────────────────────────────────────────────────────
// TestDB
// ─────────────────────────────────────────────────────────────────────────────

// TestDB verifies the database connection parameters without running any DDL.
func TestDB(params DBParams) error {
	if strings.TrimSpace(params.Host) == "" {
		return errors.New("数据库主机不能为空")
	}
	if params.Port <= 0 || params.Port > 65535 {
		return errors.New("数据库端口无效")
	}
	if strings.TrimSpace(params.User) == "" {
		return errors.New("数据库用户名不能为空")
	}
	if strings.TrimSpace(params.DBName) == "" {
		return errors.New("数据库名称不能为空")
	}

	db, err := gorm.Open(mysql.Open(params.DSN()), &gorm.Config{})
	if err != nil {
		return fmt.Errorf("连接失败: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("获取数据库实例失败: %w", err)
	}
	defer sqlDB.Close()

	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("数据库 ping 失败: %w", err)
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────────
// RunInstall
// ─────────────────────────────────────────────────────────────────────────────

// RunInstall performs the full installation:
//  1. Validate inputs
//  2. Connect to DB and run init.sql
//  3. Create admin user
//  4. Write config/config.yaml
//  5. Write data/.installed lock file
func RunInstall(req InstallRequest, initSQLPath string, configPath string) error {
	// ── 1. Validate ─────────────────────────────────────────────────────────
	if err := validateInstallRequest(req); err != nil {
		return err
	}

	// ── 2. Connect DB & run schema ────────────────────────────────────────
	db, err := gorm.Open(mysql.Open(req.DB.DSN()), &gorm.Config{})
	if err != nil {
		return fmt.Errorf("连接数据库失败: %w", err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()

	if err := runInitSQL(db, initSQLPath); err != nil {
		return fmt.Errorf("初始化数据库失败: %w", err)
	}
	// init.sql is the consolidated head of the migration set. Record every current
	// migration as applied so the startup runner doesn't re-execute conflicting
	// ALTERs on a fresh install (report 12 §P0-6).
	if err := migrate.Baseline(db, filepath.Dir(initSQLPath)); err != nil {
		return fmt.Errorf("记录数据库迁移基线失败: %w", err)
	}

	// ── 3. Create admin user ─────────────────────────────────────────────
	if err := createAdminUser(db, req.Admin); err != nil {
		return fmt.Errorf("创建管理员用户失败: %w", err)
	}

	// ── 4. Write config ──────────────────────────────────────────────────
	jwtSecret, err := generateSecret(64)
	if err != nil {
		return fmt.Errorf("生成 JWT 密钥失败: %w", err)
	}
	if err := writeConfig(req, jwtSecret, configPath); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}

	// ── 5. Write lock file ───────────────────────────────────────────────
	if err := writeLockFile(); err != nil {
		return fmt.Errorf("写入安装锁文件失败: %w", err)
	}

	return nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────────────────────────────────────

func validateInstallRequest(req InstallRequest) error {
	if strings.TrimSpace(req.DB.Host) == "" {
		return errors.New("数据库主机不能为空")
	}
	if req.DB.Port <= 0 {
		req.DB.Port = 3306
	}
	if strings.TrimSpace(req.DB.User) == "" {
		return errors.New("数据库用户名不能为空")
	}
	if strings.TrimSpace(req.DB.DBName) == "" {
		return errors.New("数据库名称不能为空")
	}
	if req.Storage.Driver != "local" && req.Storage.Driver != "s3" {
		return errors.New("存储驱动必须是 local 或 s3")
	}
	if req.Storage.Driver == "s3" {
		if req.Storage.Bucket == "" || req.Storage.Region == "" {
			return errors.New("S3 存储需要填写 Bucket 和 Region")
		}
	}
	if strings.TrimSpace(req.Site.PlatformDomain) == "" {
		return errors.New("平台域名不能为空")
	}
	if strings.TrimSpace(req.Admin.Username) == "" {
		return errors.New("管理员用户名不能为空")
	}
	if strings.TrimSpace(req.Admin.Email) == "" {
		return errors.New("管理员邮箱不能为空")
	}
	if len(req.Admin.Password) < 8 {
		return errors.New("管理员密码至少 8 位")
	}
	return nil
}

func runInitSQL(db *gorm.DB, initSQLPath string) error {
	data, err := os.ReadFile(initSQLPath)
	if err != nil {
		return fmt.Errorf("读取 init.sql 失败 (%s): %w", initSQLPath, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return err
	}

	// Split on semicolons; skip empty / comment-only statements.
	stmts := splitSQL(string(data))
	for _, stmt := range stmts {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := sqlDB.Exec(stmt); err != nil {
			// Skip duplicate-key warnings for INSERT IGNORE (already seeded).
			if strings.Contains(err.Error(), "Duplicate entry") {
				continue
			}
			return fmt.Errorf("执行 SQL 失败: %w\nSQL: %.200s", err, stmt)
		}
	}
	return nil
}

// splitSQL splits a SQL file into individual statements on semicolons,
// handling string literals and line comments.
func splitSQL(sql string) []string {
	var stmts []string
	var buf strings.Builder
	inSingleQuote := false
	inDoubleQuote := false
	inLineComment := false

	runes := []rune(sql)
	for i := 0; i < len(runes); i++ {
		ch := runes[i]

		// Line comments
		if !inSingleQuote && !inDoubleQuote && ch == '-' && i+1 < len(runes) && runes[i+1] == '-' {
			inLineComment = true
		}
		if inLineComment {
			if ch == '\n' {
				inLineComment = false
				buf.WriteRune(ch)
			}
			continue
		}

		// Toggle string literal tracking
		if ch == '\'' && !inDoubleQuote {
			inSingleQuote = !inSingleQuote
		} else if ch == '"' && !inSingleQuote {
			inDoubleQuote = !inDoubleQuote
		}

		if ch == ';' && !inSingleQuote && !inDoubleQuote {
			stmt := strings.TrimSpace(buf.String())
			if stmt != "" {
				stmts = append(stmts, stmt)
			}
			buf.Reset()
		} else {
			buf.WriteRune(ch)
		}
	}
	if stmt := strings.TrimSpace(buf.String()); stmt != "" {
		stmts = append(stmts, stmt)
	}
	return stmts
}

func createAdminUser(db *gorm.DB, params AdminParams) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(params.Password), 12)
	if err != nil {
		return err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return err
	}

	// Insert user
	uuidStr := generateUUID()
	now := time.Now().Format("2006-01-02 15:04:05")
	result, err := sqlDB.Exec(`
		INSERT INTO users (uuid, username, email, password, display_name, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 'active', ?, ?)
		ON DUPLICATE KEY UPDATE
			password = VALUES(password),
			status   = 'active'
	`, uuidStr, params.Username, params.Email, string(hash), params.Username, now, now)
	if err != nil {
		return fmt.Errorf("插入用户失败: %w", err)
	}

	userID, _ := result.LastInsertId()
	if userID == 0 {
		// ON DUPLICATE KEY — look up existing user ID
		if err := sqlDB.QueryRow("SELECT id FROM users WHERE email = ?", params.Email).Scan(&userID); err != nil {
			return fmt.Errorf("查询已有用户失败: %w", err)
		}
	}

	// Assign super_admin role
	var roleID int
	if err := sqlDB.QueryRow("SELECT id FROM roles WHERE name = 'super_admin'").Scan(&roleID); err != nil {
		return fmt.Errorf("查询 super_admin 角色失败: %w", err)
	}
	if _, err := sqlDB.Exec(`
		INSERT IGNORE INTO user_roles (user_id, role_id) VALUES (?, ?)
	`, userID, roleID); err != nil {
		return fmt.Errorf("分配角色失败: %w", err)
	}

	return nil
}

func writeConfig(req InstallRequest, jwtSecret string, configPath string) error {
	port := req.Site.Port
	if port <= 0 {
		port = 8080
	}
	contentPath := strings.TrimSpace(req.Site.ContentPath)
	if contentPath == "" {
		contentPath = "./content-files"
	}
	localBasePath := strings.TrimSpace(req.Storage.BasePath)
	if localBasePath == "" {
		localBasePath = "./storage"
	}

	var s3Section string
	if req.Storage.Driver == "s3" {
		s3Section = fmt.Sprintf(`  s3:
    bucket: %q
    region: %q
    endpoint: %q
`, req.Storage.Bucket, req.Storage.Region, req.Storage.Endpoint)
	}

	yaml := fmt.Sprintf(`# CMS Configuration — generated by install wizard on %s
# DO NOT commit secrets to version control.

server:
  port: %d
  mode: release
  platform_domain: %q

database:
  dsn: %q
  max_open_conns: 50
  max_idle_conns: 10
  conn_max_lifetime: 1h

jwt:
  secret: %q
  access_token_ttl: 15m
  refresh_token_ttl: 168h

storage:
  driver: %q
  local:
    base_path: %q
%s
content_file:
  base_path: %q

template:
  engine: go
  theme: default
  themes_dir: ./themes
  output_dir: ./public
  base_url: %q
  per_page: 20

tenant_data:
  tenant_data_root: ./data/tenants

security:
  bcrypt_cost: 12
  login_max_failures: 5
  account_lock_minutes: 15

media:
  max_image_size: 209715200
  max_video_size: 209715200

comment:
  allow_guest: true
  moderation_required: false

cache:
  driver: memory

rabbitmq:
  enabled: false

git:
  repo_base_path: ./repos

caddy:
  enabled: false
`,
		time.Now().Format("2006-01-02 15:04:05"),
		port,
		req.Site.PlatformDomain,
		req.DB.DSN(),
		jwtSecret,
		req.Storage.Driver,
		localBasePath,
		s3Section,
		contentPath,
		req.Site.BaseURL,
	)

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(configPath, []byte(yaml), 0o600)
}

func writeLockFile() error {
	if err := os.MkdirAll(filepath.Dir(lockFile), 0o755); err != nil {
		return err
	}
	return os.WriteFile(lockFile, []byte(time.Now().Format(time.RFC3339)+"\n"), 0o644)
}

func generateSecret(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func generateUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
