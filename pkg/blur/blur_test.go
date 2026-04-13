package blur

import (
	"strings"
	"testing"
)

func TestTextPreviewKeepsLeadingChars(t *testing.T) {
	html := "<p>Hello World this is a test</p>"
	cfg := Config{PreviewChars: 5}
	out := Text(html, cfg)
	// First 5 visible chars "Hello" kept, rest obfuscated
	if !strings.Contains(out, "Hello") {
		t.Errorf("expected preview 'Hello' preserved, got: %s", out)
	}
	if strings.Contains(out, "World") {
		t.Errorf("expected 'World' obfuscated, got: %s", out)
	}
}

func TestTextCJKObfuscation(t *testing.T) {
	html := "<p>你好世界测试内容</p>"
	cfg := Config{PreviewChars: 2}
	out := Text(html, cfg)
	// First 2 chars "你好" preserved, rest → █
	if !strings.Contains(out, "你好") {
		t.Errorf("expected '你好' preserved, got: %s", out)
	}
	if !strings.Contains(out, "████") {
		t.Errorf("expected CJK obfuscated to █, got: %s", out)
	}
}

func TestTextPreservesHTMLTags(t *testing.T) {
	html := `<h2>Title</h2><p>Some <strong>bold</strong> text here</p>`
	cfg := Config{PreviewChars: 0}
	out := Text(html, cfg)
	// All tags must survive
	if !strings.Contains(out, "<h2>") || !strings.Contains(out, "</h2>") {
		t.Errorf("expected h2 tags preserved, got: %s", out)
	}
	if !strings.Contains(out, "<strong>") {
		t.Errorf("expected strong tag preserved, got: %s", out)
	}
	// No original text should remain
	if strings.Contains(out, "Title") || strings.Contains(out, "Some") {
		t.Errorf("expected all text obfuscated, got: %s", out)
	}
}

func TestTextPreservesWhitespaceAndPunctuation(t *testing.T) {
	html := "<p>A, B. C!</p>"
	cfg := Config{PreviewChars: 0}
	out := Text(html, cfg)
	// Commas, periods, exclamation marks preserved
	if !strings.Contains(out, ",") || !strings.Contains(out, ".") || !strings.Contains(out, "!") {
		t.Errorf("expected punctuation preserved, got: %s", out)
	}
}

func TestImagesReplacedWithPlaceholder(t *testing.T) {
	html := `<p>Text</p><img src="/uploads/secret.jpg" alt="Photo" width="800" height="600"><p>More</p>`
	cfg := DefaultConfig()
	out := Images(html, cfg)

	if strings.Contains(out, "secret.jpg") {
		t.Errorf("original image URL should be removed, got: %s", out)
	}
	if !strings.Contains(out, cfg.PlaceholderImage) {
		t.Errorf("expected placeholder image, got: %s", out)
	}
	if !strings.Contains(out, `alt="Photo"`) {
		t.Errorf("expected alt preserved, got: %s", out)
	}
	if !strings.Contains(out, `data-original-width="800"`) {
		t.Errorf("expected width preserved, got: %s", out)
	}
}

func TestHTMLFullPipeline(t *testing.T) {
	html := `<h1>Premium Guide</h1>
<p>This article explains advanced trading strategies.</p>
<img src="/uploads/chart.png" alt="Trading Chart">
<p>详细的中文分析内容在这里展开。</p>`

	cfg := Config{PreviewChars: 10, PlaceholderImage: "/blur.svg"}
	out := HTML(html, cfg)

	// Image replaced
	if strings.Contains(out, "chart.png") {
		t.Errorf("image URL should be removed")
	}
	if !strings.Contains(out, "/blur.svg") {
		t.Errorf("placeholder not found")
	}

	// First 10 chars visible
	if !strings.Contains(out, "Premium") {
		t.Errorf("preview text should be visible")
	}
}

func TestEmptyInput(t *testing.T) {
	out := HTML("", DefaultConfig())
	if out != "" {
		t.Errorf("expected empty output for empty input, got: %s", out)
	}
}
