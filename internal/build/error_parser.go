package build

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ErrorCategory classifies who is responsible for the build error.
// The creator dashboard uses this to decide what action to suggest.
type ErrorCategory string

const (
	// ErrorCategoryTheme — template/layout error in the theme files.
	// Action: open the template editor, fix the file, rebuild.
	ErrorCategoryTheme ErrorCategory = "theme"

	// ErrorCategoryContent — invalid front matter or markdown in a content file.
	// Action: edit the content record, fix the field, republish.
	ErrorCategoryContent ErrorCategory = "content"

	// ErrorCategorySystem — infrastructure error (git, timeout, missing binary).
	// Action: contact platform support.
	ErrorCategorySystem ErrorCategory = "system"
)

// BuildErrorDetail is the structured, creator-facing error stored in
// build_notifications.error_detail.  Every field is optional except Category
// and Title — the frontend should gracefully handle missing fields.
type BuildErrorDetail struct {
	// Category indicates who is responsible and what action to take.
	Category ErrorCategory `json:"category"`

	// Title is a short, human-readable summary (≤ 60 chars).
	Title string `json:"title"`

	// File is the relative path of the offending file (template or content).
	// Populated only when we can extract it from the error output.
	// For theme errors this is relative to the theme layouts dir,
	// e.g. "partials/head.html".
	// For content errors this is the slug, e.g. "blog/my-post".
	File string `json:"file,omitempty"`

	// Line is the 1-based line number within File.
	Line int `json:"line,omitempty"`

	// Snippet is the most useful single line from the raw error output —
	// enough for the creator to understand the problem without reading the
	// full log.  Max 300 chars; truncated with "…" if longer.
	Snippet string `json:"snippet,omitempty"`

	// Hint is an actionable suggestion in plain Chinese.
	Hint string `json:"hint,omitempty"`

	// EditURL is the frontend route the creator can click to open the
	// relevant file directly in the template editor.
	// Populated by the API handler (not the notifier) since it requires
	// knowing the frontend base path.
	// Example: "/creator/themes/pang/editor?file=partials%2Fhead.html&line=23"
	EditURL string `json:"edit_url,omitempty"`

	// LogURL is the API endpoint to fetch the full build log.
	// Example: "/api/creator/build-jobs/1234/log"
	LogURL string `json:"log_url,omitempty"`
}

// Value implements driver.Valuer — GORM stores BuildErrorDetail as JSON text.
func (d BuildErrorDetail) Value() (driver.Value, error) {
	b, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner — GORM reads JSON text back into BuildErrorDetail.
func (d *BuildErrorDetail) Scan(src interface{}) error {
	if src == nil {
		return nil
	}
	var b []byte
	switch v := src.(type) {
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("BuildErrorDetail.Scan: unsupported type %T", src)
	}
	return json.Unmarshal(b, d)
}

// FriendlyError is a creator-facing error description.
type FriendlyError struct {
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Hint   string `json:"hint"`
}

func (e *FriendlyError) String() string {
	var b strings.Builder
	b.WriteString(e.Title)
	if e.File != "" {
		b.WriteString(fmt.Sprintf("\n文件: %s", e.File))
	}
	if e.Line > 0 {
		b.WriteString(fmt.Sprintf("\n行号: %d", e.Line))
	}
	b.WriteString(fmt.Sprintf("\n详情: %s", e.Detail))
	if e.Hint != "" {
		b.WriteString(fmt.Sprintf("\n\n提示: %s", e.Hint))
	}
	return b.String()
}

// Go template error: "template: blog/layouts/partials/header.html:12: unexpected '}' in command"
var goTemplateErrRe = regexp.MustCompile(`template:\s*(.+?):(\d+):\s*(.+)`)

// Hugo error patterns.
// Hugo v0.112+ writes errors to stderr in these formats:
//
//	ERROR render of "page" failed: ... "layouts/partials/head.html:23:1": ...
//	Error: ... line 14: ... (older versions)
//	failed to render pages: render of "section" failed: ...
var (
	// "ERROR render of "page" failed: execute of template failed: ..."
	hugoRenderErrRe = regexp.MustCompile(`(?i)ERROR\s+render of "([^"]+)" failed:\s*(.+)`)
	// Hugo template file + line from nested error message:
	// `"layouts/partials/head.html:23:1"` or `layouts/_default/baseof.html:5:16`
	hugoFileLineRe = regexp.MustCompile(`"?([^"\s]+\.html):(\d+)(?::\d+)?"?`)
	// Hugo "Error: ..." top-level line
	hugoTopErrRe = regexp.MustCompile(`(?i)^Error:\s*(.+)`)
	// Hugo "not found" — missing template or partial
	hugoNotFoundRe = regexp.MustCompile(`(?i)(template|partial|layout)\s+"([^"]+)"\s+not found`)
	// Hugo binary missing
	hugoBinMissingRe = regexp.MustCompile(`(?i)(executable file not found|no such file|hugo.*not found)`)
)

// ParseBuildError converts a raw error into a creator-friendly description.
func ParseBuildError(err error) *FriendlyError {
	msg := err.Error()

	// ── Hugo binary not installed / wrong path ─────────────────────────────
	if hugoBinMissingRe.MatchString(msg) && strings.Contains(msg, "hugo") {
		return &FriendlyError{
			Title:  "Hugo 未安装",
			Detail: "找不到 hugo 可执行文件，无法完成构建。",
			Hint:   "请在服务器上安装 Hugo (https://gohugo.io/installation/)，或在配置文件中设置正确的 build.hugo.bin 路径",
		}
	}

	// ── Hugo render / template error ───────────────────────────────────────
	if strings.Contains(msg, "hugo: build failed") {
		// Try to extract file + line from the embedded hugo output.
		file, line := extractHugoFileLine(msg)

		// "not found" → theme/partial missing
		if m := hugoNotFoundRe.FindStringSubmatch(msg); m != nil {
			return &FriendlyError{
				File:   file,
				Line:   line,
				Title:  "主题模板缺失",
				Detail: fmt.Sprintf("找不到 %s %q，请确认主题文件完整", m[1], m[2]),
				Hint:   "检查主题目录是否挂载正确，或尝试重新下载主题",
			}
		}

		// Generic Hugo render error with file+line
		if file != "" {
			detail := extractHugoErrorDetail(msg)
			return &FriendlyError{
				File:   file,
				Line:   line,
				Title:  "Hugo 模板渲染错误",
				Detail: fmt.Sprintf("文件 %s 第 %d 行: %s", file, line, detail),
				Hint:   "请检查主题模板语法，或联系主题作者",
			}
		}

		// Fallback: include the first meaningful Hugo error line
		detail := extractHugoErrorDetail(msg)
		return &FriendlyError{
			Title:  "Hugo 构建失败",
			Detail: detail,
			Hint:   "查看构建日志获取详情",
		}
	}

	// ── Go template syntax error ───────────────────────────────────────────
	if m := goTemplateErrRe.FindStringSubmatch(msg); m != nil {
		return &FriendlyError{
			File:   m[1],
			Line:   atoi(m[2]),
			Title:  "模板语法错误",
			Detail: fmt.Sprintf("文件 %s 第 %s 行: %s", m[1], m[2], m[3]),
			Hint:   "请检查模板中的 {{ }} 标签是否正确闭合",
		}
	}

	// ── Markdown rendering error ───────────────────────────────────────────
	if strings.Contains(msg, "goldmark") || strings.Contains(msg, "markdown") {
		return &FriendlyError{
			Title:  "Markdown 渲染错误",
			Detail: msg,
			Hint:   "请检查 Markdown 格式是否正确",
		}
	}

	// ── Git error ─────────────────────────────────────────────────────────
	if strings.Contains(msg, "git") || strings.Contains(msg, "repository") {
		return &FriendlyError{
			Title:  "Git 仓库错误",
			Detail: msg,
			Hint:   "请检查 Git 仓库连接是否正常",
		}
	}

	// ── Timeout ───────────────────────────────────────────────────────────
	if strings.Contains(msg, "超时") || strings.Contains(msg, "timeout") {
		return &FriendlyError{
			Title:  "构建超时",
			Detail: msg,
			Hint:   "请减少内容数量或简化模板后重试",
		}
	}

	// ── Default ───────────────────────────────────────────────────────────
	return &FriendlyError{
		Title:  "构建失败",
		Detail: msg,
		Hint:   "请联系管理员",
	}
}

// extractHugoFileLine scans embedded Hugo output for the first file:line reference.
func extractHugoFileLine(msg string) (file string, line int) {
	if m := hugoFileLineRe.FindStringSubmatch(msg); m != nil {
		return m[1], atoi(m[2])
	}
	return "", 0
}

// extractHugoErrorDetail returns the most useful single-line summary from the
// embedded Hugo output block (the part after "--- hugo output ---").
func extractHugoErrorDetail(msg string) string {
	// Prefer the "ERROR ..." or "Error: ..." line from Hugo's own output.
	for _, line := range strings.Split(msg, "\n") {
		line = strings.TrimSpace(line)
		if m := hugoRenderErrRe.FindStringSubmatch(line); m != nil {
			return strings.TrimSpace(m[2])
		}
		if m := hugoTopErrRe.FindStringSubmatch(line); m != nil {
			return strings.TrimSpace(m[1])
		}
	}
	// Fallback: first non-empty line
	for _, line := range strings.Split(msg, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return msg
}

// ParseBuildErrorDetail converts a raw build error into the structured
// BuildErrorDetail that is stored in build_notifications.error_detail and
// surfaced directly to the creator dashboard.
//
// It reuses the same pattern-matching logic as ParseBuildError but returns
// a richer, machine-readable type with an ErrorCategory so the frontend can
// render the appropriate action (edit template / edit content / contact support).
func ParseBuildErrorDetail(err error, buildJobID uint64) BuildErrorDetail {
	friendly := ParseBuildError(err)
	msg := err.Error()

	d := BuildErrorDetail{
		Title:  friendly.Title,
		File:   friendly.File,
		Line:   friendly.Line,
		Hint:   friendly.Hint,
	}

	// Derive category from the FriendlyError title / message patterns.
	switch {
	case strings.Contains(msg, "hugo: build failed"),
		strings.Contains(friendly.Title, "Hugo"),
		strings.Contains(friendly.Title, "模板"):
		d.Category = ErrorCategoryTheme

	case strings.Contains(msg, "goldmark"),
		strings.Contains(msg, "markdown"),
		strings.Contains(friendly.Title, "Markdown"),
		strings.Contains(friendly.Title, "内容"):
		d.Category = ErrorCategoryContent

	default:
		d.Category = ErrorCategorySystem
	}

	// Snippet: the single most meaningful line, capped at 300 chars.
	snippet := friendly.Detail
	if snippet == "" {
		snippet = extractHugoErrorDetail(msg)
	}
	if len(snippet) > 300 {
		snippet = snippet[:297] + "…"
	}
	d.Snippet = snippet

	// Log URL: stable path the frontend can fetch for the full log.
	if buildJobID > 0 {
		d.LogURL = fmt.Sprintf("/api/creator/build-jobs/%d/log", buildJobID)
	}

	return d
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
