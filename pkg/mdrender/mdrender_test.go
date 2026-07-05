package mdrender

import (
	"strings"
	"testing"
)

func TestToHTML_CanonicalConfig(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string // substring expected in output
	}{
		{"heading auto id", "# Hello World", `id="hello-world"`},
		{"gfm strikethrough", "~~gone~~", "<del>"},
		{"gfm table", "| a | b |\n|---|---|\n| 1 | 2 |", "<table>"},
		{"gfm tasklist", "- [x] done", `type="checkbox"`},
		{"footnote", "text[^1]\n\n[^1]: note", `class="footnotes"`},
		{"raw html passthrough (unsafe)", `<div class="x">y</div>`, `<div class="x">`},
	}
	for _, c := range cases {
		out, err := ToHTML(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: output %q missing %q", c.name, out, c.want)
		}
	}
}

// Hugo shortcodes / render hooks are NOT executed — they survive as source text
// (goldmark treats them as plain text), which is the intended preview behavior.
func TestToHTML_ShortcodesStayAsSource(t *testing.T) {
	out, err := ToHTML("before {{< youtube abc123 >}} after")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "youtube abc123") {
		t.Fatalf("shortcode should remain as source text, got %q", out)
	}
	// And it must NOT have been turned into an embed/iframe.
	if strings.Contains(out, "<iframe") {
		t.Fatalf("shortcode must not be executed in preview, got %q", out)
	}
}

func TestExpandPlatformShortcodesVideo(t *testing.T) {
	out := ExpandPlatformShortcodes(`before {{< video src="/api/v1/media/id/file" title="demo.mp4" >}} after`)
	if !strings.Contains(out, `<video controls preload="metadata">`) {
		t.Fatalf("video shortcode was not expanded: %q", out)
	}
	if !strings.Contains(out, `<source src="/api/v1/media/id/file?v=1" type="video/mp4">`) {
		t.Fatalf("video source missing: %q", out)
	}
	if strings.Contains(out, "{{< video") {
		t.Fatalf("raw shortcode leaked: %q", out)
	}
}

func TestToHTMLWithPlatformShortcodes(t *testing.T) {
	out, err := ToHTMLWithPlatformShortcodes(`{{< youtube id="abc123" title="Demo" >}}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `<iframe src="https://www.youtube.com/embed/abc123"`) {
		t.Fatalf("youtube shortcode was not expanded: %q", out)
	}
}
