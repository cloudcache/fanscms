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

// Handlebars error: "raymond: partials/header: Parse error on line 8: ..."
var handlebarsErrRe = regexp.MustCompile(`raymond:\s*(.+?):\s*[Pp]arse error on line (\d+):\s*(.*)`)

// ParseBuildError converts a raw error into a creator-friendly description.
func ParseBuildError(err error) *FriendlyError {
	msg := err.Error()

	// Go template syntax error
	if m := goTemplateErrRe.FindStringSubmatch(msg); m != nil {
		return &FriendlyError{
			File:   m[1],
			Line:   atoi(m[2]),
			Title:  "模板语法错误",
			Detail: fmt.Sprintf("文件 %s 第 %s 行: %s", m[1], m[2], m[3]),
			Hint:   "请检查模板中的 {{ }} 标签是否正确闭合",
		}
	}

	// Handlebars error
	if m := handlebarsErrRe.FindStringSubmatch(msg); m != nil {
		return &FriendlyError{
			File:   m[1],
			Line:   atoi(m[2]),
			Title:  "Handlebars 模板错误",
			Detail: fmt.Sprintf("文件 %s 第 %s 行: %s", m[1], m[2], m[3]),
			Hint:   "请检查 Handlebars 模板语法",
		}
	}

	// Markdown rendering error
	if strings.Contains(msg, "goldmark") || strings.Contains(msg, "markdown") {
		return &FriendlyError{
			Title:  "Markdown 渲染错误",
			Detail: msg,
			Hint:   "请检查 Markdown 格式是否正确",
		}
	}

	// Git error
	if strings.Contains(msg, "git") || strings.Contains(msg, "repository") {
		return &FriendlyError{
			Title:  "Git 仓库错误",
			Detail: msg,
			Hint:   "请检查 Git 仓库连接是否正常",
		}
	}

	// Timeout
	if strings.Contains(msg, "超时") || strings.Contains(msg, "timeout") {
		return &FriendlyError{
			Title:  "构建超时",
			Detail: msg,
			Hint:   "请减少内容数量或简化模板后重试",
		}
	}

	// Default
	return &FriendlyError{
		Title:  "构建失败",
		Detail: msg,
		Hint:   "请联系管理员",
	}
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
