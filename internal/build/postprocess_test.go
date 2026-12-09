package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeHTMLFile(t *testing.T, dir, rel, body string) string {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestPostProcess_InjectsCreditWhenMissing(t *testing.T) {
	dir := t.TempDir()
	html := `<!DOCTYPE html><html lang="zh"><head></head><body><h1>hi</h1></body></html>`
	writeHTMLFile(t, dir, "index.html", html)

	rep, err := PostProcess(PostProcessOptions{
		PublicDir:    dir,
		InsertCredit: true,
		CreditHTML:   `<div class="cms-credit">test</div>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.CreditsInjected != 1 {
		t.Fatalf("CreditsInjected = %d, want 1", rep.CreditsInjected)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if !strings.Contains(string(got), `<div class="cms-credit">test</div></body>`) {
		t.Errorf("credit not inserted before </body>: %s", got)
	}
}

func TestPostProcess_SkipsCreditWhenAlreadyPresent(t *testing.T) {
	dir := t.TempDir()
	html := `<html><body><div class="cms-credit">existing</div></body></html>`
	writeHTMLFile(t, dir, "index.html", html)

	rep, err := PostProcess(PostProcessOptions{
		PublicDir:    dir,
		InsertCredit: true,
		CreditHTML:   `<div class="cms-credit">test</div>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.CreditsInjected != 0 {
		t.Fatalf("expected no injection, got %d", rep.CreditsInjected)
	}
}

func TestPostProcess_NoticeOnlyOnUnsupportedLang(t *testing.T) {
	dir := t.TempDir()
	writeHTMLFile(t, dir, "zh.html",
		`<!DOCTYPE html><html lang="zh"><body><h1>z</h1></body></html>`)
	writeHTMLFile(t, dir, "en.html",
		`<!DOCTYPE html><html lang="en"><body><h1>e</h1></body></html>`)

	rep, err := PostProcess(PostProcessOptions{
		PublicDir:        dir,
		ChromeLangs:      map[string]bool{"en": true},
		NoticeHTMLByLang: map[string]string{"en": `<div class="cms-chrome-notice">en notice</div>`},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.NoticesInjected != 1 {
		t.Fatalf("expected 1 notice (en only), got %d", rep.NoticesInjected)
	}

	zh, _ := os.ReadFile(filepath.Join(dir, "zh.html"))
	if strings.Contains(string(zh), "cms-chrome-notice") {
		t.Errorf("zh page should not have notice")
	}
	en, _ := os.ReadFile(filepath.Join(dir, "en.html"))
	if !strings.Contains(string(en), "en notice") {
		t.Errorf("en page should have notice; got: %s", en)
	}
}

func TestPostProcess_LangSubtagNormalised(t *testing.T) {
	dir := t.TempDir()
	writeHTMLFile(t, dir, "page.html",
		`<html lang="zh-Hans"><body>x</body></html>`)

	rep, _ := PostProcess(PostProcessOptions{
		PublicDir:        dir,
		ChromeLangs:      map[string]bool{"zh": true},
		NoticeHTMLByLang: map[string]string{"zh": `<div class="cms-chrome-notice">x</div>`},
	})
	if rep.NoticesInjected != 1 {
		t.Fatalf("zh-Hans should match zh, got %d", rep.NoticesInjected)
	}
}

func TestPostProcess_BothInOneFile(t *testing.T) {
	dir := t.TempDir()
	writeHTMLFile(t, dir, "x.html",
		`<html lang="en"><body><h1>x</h1></body></html>`)

	rep, _ := PostProcess(PostProcessOptions{
		PublicDir:        dir,
		InsertCredit:     true,
		CreditHTML:       `<div class="cms-credit">c</div>`,
		ChromeLangs:      map[string]bool{"en": true},
		NoticeHTMLByLang: map[string]string{"en": `<div class="cms-chrome-notice">n</div>`},
	})
	if rep.CreditsInjected != 1 || rep.NoticesInjected != 1 {
		t.Fatalf("expected both injected, got credit=%d notice=%d",
			rep.CreditsInjected, rep.NoticesInjected)
	}
	out, _ := os.ReadFile(filepath.Join(dir, "x.html"))
	if !strings.Contains(string(out), "cms-credit") || !strings.Contains(string(out), "cms-chrome-notice") {
		t.Errorf("expected both markers, got: %s", out)
	}
}

func TestPostProcess_NonHTMLIgnored(t *testing.T) {
	dir := t.TempDir()
	writeHTMLFile(t, dir, "sitemap.xml",
		`<urlset xmlns="..."><url><loc>https://x.com</loc></url></urlset>`)
	writeHTMLFile(t, dir, "robots.txt", "User-agent: *")

	rep, _ := PostProcess(PostProcessOptions{
		PublicDir:    dir,
		InsertCredit: true,
		CreditHTML:   `<div class="cms-credit">c</div>`,
	})
	if rep.CreditsInjected != 0 {
		t.Errorf("non-html files should be ignored, got %d", rep.CreditsInjected)
	}
}

func TestDefaultCreditHTML_Escaping(t *testing.T) {
	got := DefaultCreditHTML(`Test "site" <x>`, "Plat&form", "https://x.com?a=1&b=2")
	if !strings.Contains(got, "Test &quot;site&quot;") {
		t.Errorf("title not escaped: %s", got)
	}
	if !strings.Contains(got, "Plat&amp;form") {
		t.Errorf("platform name not escaped: %s", got)
	}
	if !strings.Contains(got, `href="https://x.com?a=1&amp;b=2"`) {
		t.Errorf("url not escaped: %s", got)
	}
}

func TestDetectPageLang(t *testing.T) {
	cases := []struct {
		html, want string
	}{
		{`<html lang="zh">`, "zh"},
		{`<html lang="en">`, "en"},
		{`<html lang="zh-CN">`, "zh"},
		{`<html lang="zh-Hans">`, "zh"},
		{`<html><head>`, ""},
		{`<HTML LANG='ja'>`, "ja"},
	}
	for _, c := range cases {
		if got := detectPageLang([]byte(c.html)); got != c.want {
			t.Errorf("detectPageLang(%q) = %q, want %q", c.html, got, c.want)
		}
	}
}
