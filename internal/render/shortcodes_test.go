package render

import (
	"strings"
	"testing"
)

func TestParseScArgs(t *testing.T) {
	tests := []struct {
		input string
		want  map[string]string
	}{
		{``, map[string]string{}},
		{` id="abc123"`, map[string]string{"id": "abc123"}},
		{` platform="youtube" id="dQw"`, map[string]string{"platform": "youtube", "id": "dQw"}},
		{` key='single'`, map[string]string{"key": "single"}},
		{` bare=value`, map[string]string{"bare": "value"}},
		{` a="1" b='2' c=3`, map[string]string{"a": "1", "b": "2", "c": "3"}},
	}
	for _, tt := range tests {
		got := parseScArgs(tt.input)
		if len(got) != len(tt.want) {
			t.Errorf("parseScArgs(%q): got %d args, want %d", tt.input, len(got), len(tt.want))
			continue
		}
		for k, v := range tt.want {
			if got[k] != v {
				t.Errorf("parseScArgs(%q)[%s] = %q, want %q", tt.input, k, got[k], v)
			}
		}
	}
}

func TestBuiltinYouTube(t *testing.T) {
	sc := builtinShortcodes["youtube"]
	html := sc.Render(map[string]string{"id": "dQw4w9WgXcQ"}, "")
	if !strings.Contains(html, "youtube.com/embed/dQw4w9WgXcQ") {
		t.Errorf("youtube shortcode missing embed URL, got:\n%s", html)
	}
	if !strings.Contains(html, "video-embed--youtube") {
		t.Error("youtube shortcode missing CSS class")
	}
}

func TestBuiltinBilibili(t *testing.T) {
	sc := builtinShortcodes["bilibili"]
	html := sc.Render(map[string]string{"id": "BV1xx411c7mD", "page": "2"}, "")
	if !strings.Contains(html, "bvid=BV1xx411c7mD") {
		t.Errorf("bilibili shortcode missing bvid, got:\n%s", html)
	}
	if !strings.Contains(html, "page=2") {
		t.Error("bilibili shortcode missing page param")
	}
}

func TestBuiltinVideoSelfHosted(t *testing.T) {
	sc := builtinShortcodes["video"]
	html := sc.Render(map[string]string{"src": "/uploads/demo.mp4", "poster": "/thumb.jpg"}, "")
	if !strings.Contains(html, "/uploads/demo.mp4") {
		t.Error("video shortcode missing src")
	}
	if !strings.Contains(html, `poster="/thumb.jpg"`) {
		t.Error("video shortcode missing poster")
	}
}

func TestBuiltinFigure(t *testing.T) {
	sc := builtinShortcodes["figure"]
	html := sc.Render(map[string]string{"src": "/photo.jpg", "caption": "Nice photo", "width": "600"}, "")
	if !strings.Contains(html, `<figcaption>Nice photo</figcaption>`) {
		t.Error("figure shortcode missing figcaption")
	}
	if !strings.Contains(html, `width="600"`) {
		t.Error("figure shortcode missing width")
	}
}

func TestBuiltinCallout(t *testing.T) {
	sc := builtinShortcodes["callout"]
	html := sc.Render(map[string]string{"type": "warning", "title": "注意"}, "This is important")
	if !strings.Contains(html, "callout--warning") {
		t.Error("callout shortcode missing type class")
	}
	if !strings.Contains(html, "注意") {
		t.Error("callout shortcode missing title")
	}
	if !strings.Contains(html, "This is important") {
		t.Error("callout shortcode missing inner content")
	}
}

func TestBuiltinButton(t *testing.T) {
	sc := builtinShortcodes["button"]
	html := sc.Render(map[string]string{"url": "/pricing", "text": "Subscribe", "style": "primary"}, "")
	if !strings.Contains(html, `href="/pricing"`) {
		t.Error("button shortcode missing href")
	}
	if !strings.Contains(html, "btn--primary") {
		t.Error("button shortcode missing style class")
	}
}

func TestBuiltinGallery(t *testing.T) {
	sc := builtinShortcodes["gallery"]
	inner := "![](img1.jpg)\n![](img2.jpg)"
	html := sc.Render(map[string]string{"columns": "2"}, inner)
	if !strings.Contains(html, "gallery--cols-2") {
		t.Error("gallery shortcode missing columns class")
	}
	if !strings.Contains(html, "img1.jpg") {
		t.Error("gallery shortcode missing inner content")
	}
}

func TestBuiltinDetails(t *testing.T) {
	sc := builtinShortcodes["details"]
	html := sc.Render(map[string]string{"summary": "点击展开", "open": "true"}, "Hidden content")
	if !strings.Contains(html, "<details") {
		t.Error("details shortcode missing details tag")
	}
	if !strings.Contains(html, " open") {
		t.Error("details shortcode missing open attribute")
	}
	if !strings.Contains(html, "点击展开") {
		t.Error("details shortcode missing summary")
	}
}

func TestBuiltinDivider(t *testing.T) {
	sc := builtinShortcodes["divider"]
	html := sc.Render(map[string]string{"style": "dashed"}, "")
	if !strings.Contains(html, "divider--dashed") {
		t.Error("divider shortcode missing style class")
	}
}

func TestBuiltinEmbed(t *testing.T) {
	sc := builtinShortcodes["embed"]
	html := sc.Render(map[string]string{"url": "https://codepen.io/pen/123", "width": "100%", "height": "400"}, "")
	if !strings.Contains(html, "codepen.io/pen/123") {
		t.Error("embed shortcode missing url")
	}
	if !strings.Contains(html, `width="100%"`) {
		t.Error("embed shortcode missing width")
	}
}

func TestBuiltinCodeblock(t *testing.T) {
	sc := builtinShortcodes["codeblock"]
	html := sc.Render(map[string]string{"lang": "go", "title": "main.go"}, "func main() {}")
	if !strings.Contains(html, "language-go") {
		t.Error("codeblock shortcode missing language class")
	}
	if !strings.Contains(html, "main.go") {
		t.Error("codeblock shortcode missing title")
	}
}

func TestPick(t *testing.T) {
	if pick("", "", "c") != "c" {
		t.Error("pick should skip empty strings")
	}
	if pick("a", "b") != "a" {
		t.Error("pick should return first non-empty")
	}
	if pick("", "") != "" {
		t.Error("pick should return empty if all empty")
	}
}
