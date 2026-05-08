package build

// postprocess.go — Layer 4 of the theme-fallback architecture.
//
// After Hugo emits public/, scan every *.html file and inject pieces the
// theme may have skipped:
//
//   1. cms-credit ("Powered by") — when the theme uses its own baseof and
//      never calls partials/cms-footer-credit.html.
//
//   2. cms-chrome-notice — when the current page's language is in the set
//      of languages the theme does not natively support.
//
// Idempotent: pages that already contain the marker (cms-credit /
// cms-chrome-notice) are left alone, so a second build run produces
// identical output.
//
// Driven by ChromeLangs, which is the language set computed by the
// exporter (site.declared ∖ theme.supports). When the set is empty, the
// notice injection is a no-op for every page.
//
// See docs/theme-fallback-architecture.md §7.

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// PostProcessOptions configures the post-processor.
type PostProcessOptions struct {
	// PublicDir is the Hugo output root (the directory containing
	// index.html, posts/, etc.).
	PublicDir string

	// InsertCredit toggles cms-credit injection. P0 always true; P1 may
	// disable for paid-plan tenants that have hide_credit capability.
	InsertCredit bool

	// CreditHTML is the snippet inserted before </body>. Should match the
	// markup produced by partials/cms-footer-credit.html so a single CSS
	// rule covers both cases.
	CreditHTML string

	// InsertAuthBar toggles the floating auth navigation bar injection.
	// When true, a theme-agnostic floating bar with login/register/subscribe
	// links is injected into every HTML page. This ensures imported/custom
	// themes always expose auth entry points.
	InsertAuthBar bool

	// AuthBarHTML is the snippet inserted after <body>. Self-contained CSS.
	AuthBarHTML string

	// ChromeLangs are the languages for which the theme has no native i18n
	// dictionary (set membership lookup). Empty = no chrome-notice injection.
	ChromeLangs map[string]bool

	// NoticeHTMLByLang provides per-language pre-rendered notice snippets.
	// Keyed by language code; the lookup falls back to NoticeHTMLByLang[""]
	// for unknown languages.
	NoticeHTMLByLang map[string]string

	// Log is optional, called once per file modified for diagnostics.
	Log func(format string, args ...any)

	// Concurrency caps parallel file processing. Default = runtime.NumCPU().
	Concurrency int
}

// PostProcessReport summarises what was modified.
type PostProcessReport struct {
	FilesScanned     int `json:"files_scanned"`
	CreditsInjected  int `json:"credits_injected"`
	NoticesInjected  int `json:"notices_injected"`
	AuthBarsInjected int `json:"auth_bars_injected"`
}

// PostProcess walks PublicDir and applies all enabled post-processors.
// Performance: ~50MB total per second on a single core; runs concurrently
// when Concurrency > 1.
func PostProcess(opts PostProcessOptions) (*PostProcessReport, error) {
	if opts.PublicDir == "" {
		return nil, fmt.Errorf("postprocess: PublicDir is required")
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	rep := &PostProcessReport{}
	var mu sync.Mutex
	logf := opts.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}

	creditBytes := []byte(opts.CreditHTML)
	authBarBytes := []byte(opts.AuthBarHTML)

	type job struct{ path string }
	jobs := make(chan job, opts.Concurrency*4)
	errs := make(chan error, opts.Concurrency)
	var wg sync.WaitGroup

	worker := func() {
		defer wg.Done()
		for j := range jobs {
			cred, notice, authBar, err := processOneHTML(j.path, opts, creditBytes, authBarBytes)
			if err != nil {
				errs <- fmt.Errorf("postprocess %s: %w", j.path, err)
				continue
			}
			mu.Lock()
			rep.FilesScanned++
			if cred {
				rep.CreditsInjected++
			}
			if notice {
				rep.NoticesInjected++
			}
			if authBar {
				rep.AuthBarsInjected++
			}
			mu.Unlock()
			if cred || notice || authBar {
				logf("modified %s (credit=%v, notice=%v, authBar=%v)", j.path, cred, notice, authBar)
			}
		}
	}

	for i := 0; i < opts.Concurrency; i++ {
		wg.Add(1)
		go worker()
	}

	walkErr := filepath.WalkDir(opts.PublicDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".html") {
			return nil
		}
		jobs <- job{path: path}
		return nil
	})
	close(jobs)
	wg.Wait()
	close(errs)

	if walkErr != nil {
		return rep, fmt.Errorf("postprocess walk: %w", walkErr)
	}
	for e := range errs {
		// Return first error; report still useful.
		return rep, e
	}
	return rep, nil
}

// processOneHTML applies the credit + auth-bar + chrome-notice injections to a
// single file. Returns whether each was actually injected (so the report
// counters reflect real changes).
func processOneHTML(path string, opts PostProcessOptions, credit, authBar []byte) (creditInjected, noticeInjected, authBarInjected bool, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, false, false, err
	}
	original := raw

	// Auth bar injection — floating login/register/subscribe bar after <body>.
	if opts.InsertAuthBar && len(authBar) > 0 && !bytes.Contains(raw, []byte("cms-auth-bar")) {
		if newRaw, ok := injectAfterBodyTag(raw, authBar); ok {
			raw = newRaw
			authBarInjected = true
		}
	}

	// Credit injection — only if missing and feature enabled.
	if opts.InsertCredit && len(credit) > 0 && !bytes.Contains(raw, []byte("cms-credit")) {
		if newRaw, ok := injectBeforeBodyEnd(raw, credit); ok {
			raw = newRaw
			creditInjected = true
		}
	}

	// Chrome notice — only when this page's language is in the unsupported set.
	if len(opts.ChromeLangs) > 0 && !bytes.Contains(raw, []byte("cms-chrome-notice")) {
		if lang := detectPageLang(raw); lang != "" && opts.ChromeLangs[lang] {
			snippet := opts.NoticeHTMLByLang[lang]
			if snippet == "" {
				snippet = opts.NoticeHTMLByLang[""]
			}
			if snippet != "" {
				if newRaw, ok := injectAfterBodyTag(raw, []byte(snippet)); ok {
					raw = newRaw
					noticeInjected = true
				}
			}
		}
	}

	if !bytes.Equal(raw, original) {
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			return creditInjected, noticeInjected, authBarInjected, err
		}
	}
	return creditInjected, noticeInjected, authBarInjected, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// HTML manipulation helpers — intentionally regex/byte-based, not html/parse.
//
// We mutate one or two single tags per file; running a full DOM parser would
// cost 10-50× the runtime for zero correctness benefit.
// ─────────────────────────────────────────────────────────────────────────────

// injectBeforeBodyEnd inserts payload immediately before the LAST </body> in
// raw. Returns ok=false when no </body> tag is present.
func injectBeforeBodyEnd(raw, payload []byte) ([]byte, bool) {
	idx := bytes.LastIndex(bytes.ToLower(raw), []byte("</body>"))
	if idx < 0 {
		return raw, false
	}
	out := make([]byte, 0, len(raw)+len(payload))
	out = append(out, raw[:idx]...)
	out = append(out, payload...)
	out = append(out, raw[idx:]...)
	return out, true
}

// injectAfterBodyTag inserts payload right after the opening <body…> tag.
func injectAfterBodyTag(raw, payload []byte) ([]byte, bool) {
	bodyStart := bytes.Index(bytes.ToLower(raw), []byte("<body"))
	if bodyStart < 0 {
		return raw, false
	}
	closeIdx := bytes.IndexByte(raw[bodyStart:], '>')
	if closeIdx < 0 {
		return raw, false
	}
	insertAt := bodyStart + closeIdx + 1
	out := make([]byte, 0, len(raw)+len(payload))
	out = append(out, raw[:insertAt]...)
	out = append(out, payload...)
	out = append(out, raw[insertAt:]...)
	return out, true
}

var langAttrRe = regexp.MustCompile(`(?i)<html[^>]*\blang\s*=\s*["']([^"']+)["']`)

// detectPageLang extracts the lang= attribute from <html>. Returns "" when
// not found (in which case we conservatively skip language-conditional
// injections rather than guess).
func detectPageLang(raw []byte) string {
	m := langAttrRe.FindSubmatch(raw)
	if len(m) < 2 {
		return ""
	}
	// Hugo emits forms like "en", "zh-cn", "zh-Hans" — normalise to lowercase
	// primary subtag for set membership lookup.
	full := strings.ToLower(string(m[1]))
	if dash := strings.IndexByte(full, '-'); dash > 0 {
		return full[:dash]
	}
	return full
}

// DefaultCreditHTML returns the markup produced by the cms-footer-credit.html
// partial in template form. Rendered server-side here so the post-processor
// has something to inject into themes that bypass the partial.
//
// Note: kept simple — no platform_url interpolation. The post-processor runs
// without the .Site context, so we accept slightly less polish than the
// rendered partial.
func DefaultCreditHTML(siteTitle, platformName, platformURL string) string {
	if platformName == "" {
		platformName = "CMS"
	}
	var brand string
	if platformURL != "" {
		brand = fmt.Sprintf(`<a href="%s" rel="noopener">%s</a>`, htmlEscape(platformURL), htmlEscape(platformName))
	} else {
		brand = htmlEscape(platformName)
	}
	return fmt.Sprintf(
		`<div class="cms-credit"><span>%s · Powered by %s</span></div>`,
		htmlEscape(siteTitle), brand,
	)
}

// DefaultNoticeHTML returns chrome-notice markup for a specific language.
// Localised text is provided by caller (sourced from the merged i18n bundle).
func DefaultNoticeHTML(message string) string {
	return fmt.Sprintf(
		`<div class="cms-chrome-notice" role="status">`+
			`<span class="cms-chrome-notice-icon">ℹ</span>`+
			`<span>%s</span>`+
			`<button type="button" onclick="this.parentElement.remove()" aria-label="dismiss">×</button>`+
			`</div>`,
		htmlEscape(message),
	)
}

// DefaultAuthBarHTML returns a self-contained floating auth bar snippet.
// Injected after <body> by the post-processor into every page, regardless
// of theme. It detects the access_token cookie at runtime and hides itself
// when the user is already logged in.
func DefaultAuthBarHTML(siteName string) string {
	return `<div class="cms-auth-bar" id="cms-auth-bar">
<style>
.cms-auth-bar{position:fixed;top:0;left:0;right:0;z-index:99999;background:rgba(255,255,255,.97);backdrop-filter:blur(8px);border-bottom:1px solid #e5e7eb;padding:.5rem 1rem;display:flex;align-items:center;justify-content:space-between;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;font-size:.85rem;box-shadow:0 1px 3px rgba(0,0,0,.05);transition:transform .3s ease}
.cms-auth-bar.hidden{transform:translateY(-100%)}
.cms-auth-bar-left{color:#374151;font-weight:500}
.cms-auth-bar-right{display:flex;gap:.5rem;align-items:center}
.cms-auth-bar a{text-decoration:none;padding:.35rem .9rem;border-radius:6px;font-size:.82rem;font-weight:500;transition:all .15s}
.cms-auth-bar .cms-ab-login{color:#0d6efd;border:1px solid #0d6efd}
.cms-auth-bar .cms-ab-login:hover{background:#0d6efd;color:#fff}
.cms-auth-bar .cms-ab-register{color:#6b7280;border:1px solid #d1d5db}
.cms-auth-bar .cms-ab-register:hover{background:#f3f4f6}
.cms-auth-bar .cms-ab-subscribe{background:#0d6efd;color:#fff;border:1px solid #0d6efd}
.cms-auth-bar .cms-ab-subscribe:hover{background:#0b5ed7}
.cms-auth-bar .cms-ab-dismiss{background:none;border:none;color:#9ca3af;cursor:pointer;padding:.25rem;font-size:1.1rem;line-height:1}
.cms-auth-bar .cms-ab-dismiss:hover{color:#374151}
</style>
<div class="cms-auth-bar-left">` + htmlEscape(siteName) + `</div>
<div class="cms-auth-bar-right">
<a href="/subscribe" class="cms-ab-subscribe">订阅</a>
<a href="/login" class="cms-ab-login">登录</a>
<a href="/register" class="cms-ab-register">注册</a>
<button class="cms-ab-dismiss" onclick="document.getElementById('cms-auth-bar').classList.add('hidden')" aria-label="关闭">×</button>
</div>
<script>(function(){var c=document.cookie;var loggedIn=c&&c.indexOf('access_token=')!==-1;var el=document.getElementById('cms-auth-bar');if(loggedIn){if(el)el.classList.add('hidden');}else{if(document.body)document.body.style.paddingTop='2.75rem';}})()</script>
</div>`
}

func htmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return r.Replace(s)
}
