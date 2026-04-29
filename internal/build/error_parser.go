package build

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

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

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
