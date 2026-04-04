package build

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseGoTemplateError(t *testing.T) {
	err := fmt.Errorf(`template: blog/layouts/partials/header.html:12: unexpected "}" in command`)
	fe := ParseBuildError(err)
	assert.Equal(t, "blog/layouts/partials/header.html", fe.File)
	assert.Equal(t, 12, fe.Line)
	assert.Equal(t, "模板语法错误", fe.Title)
	assert.Contains(t, fe.Detail, "第 12 行")
}

func TestParseGoTemplateUndefinedFunc(t *testing.T) {
	err := fmt.Errorf(`template: single.html:5: function "foo" not defined`)
	fe := ParseBuildError(err)
	assert.Equal(t, "single.html", fe.File)
	assert.Equal(t, 5, fe.Line)
	assert.Equal(t, "模板语法错误", fe.Title)
}

func TestParseHandlebarsError(t *testing.T) {
	err := fmt.Errorf(`raymond: partials/header: Parse error on line 8: unexpected token`)
	fe := ParseBuildError(err)
	assert.Equal(t, "partials/header", fe.File)
	assert.Equal(t, 8, fe.Line)
	assert.Equal(t, "Handlebars 模板错误", fe.Title)
}

func TestParseMarkdownError(t *testing.T) {
	err := fmt.Errorf("goldmark: invalid syntax at line 42")
	fe := ParseBuildError(err)
	assert.Equal(t, "Markdown 渲染错误", fe.Title)
}

func TestParseGitError(t *testing.T) {
	err := fmt.Errorf("repository not found")
	fe := ParseBuildError(err)
	assert.Equal(t, "Git 仓库错误", fe.Title)
}

func TestParseTimeoutError(t *testing.T) {
	err := fmt.Errorf("构建超时 (超过 5m0s)")
	fe := ParseBuildError(err)
	assert.Equal(t, "构建超时", fe.Title)
}

func TestParseUnknownError(t *testing.T) {
	err := fmt.Errorf("something went wrong")
	fe := ParseBuildError(err)
	assert.Equal(t, "构建失败", fe.Title)
	assert.Equal(t, "请联系管理员", fe.Hint)
}

func TestFriendlyErrorString(t *testing.T) {
	fe := &FriendlyError{
		File:   "header.html",
		Line:   12,
		Title:  "模板语法错误",
		Detail: "unexpected }",
		Hint:   "check syntax",
	}
	s := fe.String()
	assert.Contains(t, s, "header.html")
	assert.Contains(t, s, "12")
	assert.Contains(t, s, "check syntax")
}
