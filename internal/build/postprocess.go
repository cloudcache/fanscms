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

	// InjectCSSFramework toggles CSS framework CDN injection. When true, the
	// post-processor checks each HTML file for an existing CSS framework
	// (Bootstrap, Tailwind, Bulma, etc.). If none is detected, Bootstrap 5
	// CDN is injected into <head> so fallback template classes work.
	InjectCSSFramework bool

	// Concurrency caps parallel file processing. Default = runtime.NumCPU().
	Concurrency int
}

// PostProcessReport summarises what was modified.
type PostProcessReport struct {
	FilesScanned         int `json:"files_scanned"`
	CreditsInjected      int `json:"credits_injected"`
	NoticesInjected      int `json:"notices_injected"`
	AuthBarsInjected     int `json:"auth_bars_injected"`
	CSSFrameworkInjected int `json:"css_framework_injected"`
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
			result, err := processOneHTML(j.path, opts, creditBytes, authBarBytes)
			if err != nil {
				errs <- fmt.Errorf("postprocess %s: %w", j.path, err)
				continue
			}
			mu.Lock()
			rep.FilesScanned++
			if result.credit {
				rep.CreditsInjected++
			}
			if result.notice {
				rep.NoticesInjected++
			}
			if result.authBar {
				rep.AuthBarsInjected++
			}
			if result.cssfw {
				rep.CSSFrameworkInjected++
			}
			mu.Unlock()
			if result.credit || result.notice || result.authBar || result.cssfw {
				logf("modified %s (credit=%v, notice=%v, authBar=%v, tailwind=%v)", j.path, result.credit, result.notice, result.authBar, result.cssfw)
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

type processResult struct {
	credit, notice, authBar, cssfw bool
}

// processOneHTML applies injections to a single file.
func processOneHTML(path string, opts PostProcessOptions, credit, authBar []byte) (processResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return processResult{}, err
	}
	original := raw
	var res processResult

	// CSS framework injection — when theme has no CSS framework, inject
	// Bootstrap 5 CDN so fallback template classes work.
	if opts.InjectCSSFramework && !hasCSSFramework(raw) {
		tag := []byte(`<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/bootstrap@5.3.3/dist/css/bootstrap.min.css" crossorigin="anonymous">`)
		if !bytes.Contains(raw, []byte("bootstrap")) {
			if newRaw, ok := injectBeforeHeadEnd(raw, tag); ok {
				raw = newRaw
				res.cssfw = true
			}
		}
	}

	// Auth bar injection — appended inside the first <nav> (or <header> fallback)
	// so the links become part of the site's own navigation regardless of theme.
	if opts.InsertAuthBar && len(authBar) > 0 && !bytes.Contains(raw, []byte("cms-auth-bar")) {
		if newRaw, ok := injectBeforeNavEnd(raw, authBar); ok {
			raw = newRaw
			res.authBar = true
		}
	}

	// Credit injection — insert inside the last </footer> so it blends with
	// the theme's own footer. Falls back to before </body> if no footer exists.
	if opts.InsertCredit && len(credit) > 0 && !bytes.Contains(raw, []byte("cms-credit")) {
		if newRaw, ok := injectBeforeFooterEnd(raw, credit); ok {
			raw = newRaw
			res.credit = true
		} else if newRaw, ok := injectBeforeBodyEnd(raw, credit); ok {
			raw = newRaw
			res.credit = true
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
					res.notice = true
				}
			}
		}
	}

	if !bytes.Equal(raw, original) {
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			return res, err
		}
	}
	return res, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// CSS framework detection
// ─────────────────────────────────────────────────────────────────────────────

// cssFrameworkSignatures are byte patterns that indicate a CSS framework is
// loaded. Checked against the <head> section of each HTML file.
var cssFrameworkSignatures = [][]byte{
	// Tailwind
	[]byte("tailwindcss"),
	[]byte("tailwind."),
	// Bootstrap
	[]byte("bootstrap"),
	// Bulma
	[]byte("bulma"),
	// Foundation
	[]byte("foundation"),
	// Materialize
	[]byte("materialize"),
}

// hasCSSFramework returns true if the HTML references a known CSS framework
// in its <head> (via link/script tags).
func hasCSSFramework(raw []byte) bool {
	lower := bytes.ToLower(raw)
	// Only scan <head> section to avoid false positives from body content.
	headEnd := bytes.Index(lower, []byte("</head>"))
	if headEnd < 0 {
		headEnd = len(lower)
	}
	head := lower[:headEnd]
	for _, sig := range cssFrameworkSignatures {
		if bytes.Contains(head, sig) {
			return true
		}
	}
	return false
}

// ─────────────────────────────────────────────────────────────────────────────
// HTML manipulation helpers — intentionally regex/byte-based, not html/parse.
//
// We mutate one or two single tags per file; running a full DOM parser would
// cost 10-50× the runtime for zero correctness benefit.
// ─────────────────────────────────────────────────────────────────────────────

// injectBeforeHeadEnd inserts payload immediately before </head>.
func injectBeforeHeadEnd(raw, payload []byte) ([]byte, bool) {
	idx := bytes.Index(bytes.ToLower(raw), []byte("</head>"))
	if idx < 0 {
		return raw, false
	}
	out := make([]byte, 0, len(raw)+len(payload)+1)
	out = append(out, raw[:idx]...)
	out = append(out, '\n')
	out = append(out, payload...)
	out = append(out, raw[idx:]...)
	return out, true
}

// injectBeforeNavEnd inserts payload before the first </nav>.
// Falls back to before the first </header>, then before </body>.
// This makes the auth links part of the existing navigation.
func injectBeforeNavEnd(raw, payload []byte) ([]byte, bool) {
	lower := bytes.ToLower(raw)
	// Prefer </nav>
	if idx := bytes.Index(lower, []byte("</nav>")); idx >= 0 {
		out := make([]byte, 0, len(raw)+len(payload))
		out = append(out, raw[:idx]...)
		out = append(out, payload...)
		out = append(out, raw[idx:]...)
		return out, true
	}
	// Fallback: </header>
	if idx := bytes.Index(lower, []byte("</header>")); idx >= 0 {
		out := make([]byte, 0, len(raw)+len(payload))
		out = append(out, raw[:idx]...)
		out = append(out, payload...)
		out = append(out, raw[idx:]...)
		return out, true
	}
	// Last resort: after <body>
	return injectAfterBodyTag(raw, payload)
}

// injectBeforeFooterEnd inserts payload immediately before the LAST </footer>
// so the credit becomes part of the theme's footer block.
func injectBeforeFooterEnd(raw, payload []byte) ([]byte, bool) {
	idx := bytes.LastIndex(bytes.ToLower(raw), []byte("</footer>"))
	if idx < 0 {
		return raw, false
	}
	out := make([]byte, 0, len(raw)+len(payload))
	out = append(out, raw[:idx]...)
	out = append(out, payload...)
	out = append(out, raw[idx:]...)
	return out, true
}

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
			`<span>%s</span>`+
			`<button type="button" onclick="this.parentElement.remove()" aria-label="dismiss">×</button>`+
			`</div>`,
		htmlEscape(message),
	)
}

// DefaultAuthBarHTML returns auth link elements injected into the site's <nav>.
//
// Not logged in → 订阅 / 登录 / 注册
// Logged in → username (hover dropdown: 创作者中心 / 充值 / 退出登录)
//
// All labels follow the page's <html lang="…"> via an i18n map so the UI
// matches the site language automatically.
//
// platformURL is used to build the 创作者中心 link.
func DefaultAuthBarHTML(platformURL string) string {
	safeURL := htmlEscape(platformURL)
	// Injected before </nav> — uses margin-left:auto to push to the right
	// and inherits the nav's font/color so it blends with any theme.
	return `<span class="cms-auth-bar" id="cms-auth-bar">
<style>
.cms-auth-bar{margin-left:auto;display:inline-flex;align-items:center;gap:6px;position:relative;font-size:inherit}
.cms-ab-subscribe{color:inherit!important;padding:4px 12px;border:1px solid currentColor;border-radius:99px;font-size:.85em;font-weight:500;text-decoration:none;opacity:.7;transition:opacity .15s}
.cms-ab-subscribe:hover{opacity:1}
.cms-auth-bar a:not(.cms-ab-subscribe){color:inherit;text-decoration:none;font-size:.85em;opacity:.6;transition:opacity .15s;padding:4px 6px}
.cms-auth-bar a:not(.cms-ab-subscribe):hover{opacity:1}
.cms-ab-menu{position:relative;display:inline-block}
.cms-ab-name{cursor:pointer;font-weight:500;font-size:.85em;padding:4px 6px;user-select:none;opacity:.7;transition:opacity .15s}
.cms-ab-name:hover{opacity:1}
.cms-ab-dd{display:none;position:absolute;right:0;top:calc(100% + 4px);min-width:140px;background:#fff;border:1px solid #e6e6e6;border-radius:6px;box-shadow:0 4px 12px rgba(0,0,0,.08);padding:4px 0;z-index:9999;white-space:nowrap}
@media(prefers-color-scheme:dark){.cms-ab-dd{background:#252525;border-color:#333}}
.cms-ab-menu:hover .cms-ab-dd{display:block}
.cms-ab-dd a,.cms-ab-dd button{display:block;width:100%;text-align:left;padding:6px 12px;font-size:.85em;color:#6b6b6b;text-decoration:none;background:none;border:none;cursor:pointer;font-family:inherit;transition:all .15s}
.cms-ab-dd a:hover,.cms-ab-dd button:hover{color:#292929;background:#f5f5f5}
@media(prefers-color-scheme:dark){.cms-ab-dd a,.cms-ab-dd button{color:#999}.cms-ab-dd a:hover,.cms-ab-dd button:hover{color:#e0e0e0;background:#333}}
.cms-ab-dd hr{border:none;border-top:1px solid #e6e6e6;margin:4px 0}
</style>
<a href="/_cms/subscribe" class="cms-ab-subscribe cms-ab-guest" data-i18n="subscribe"></a>
<a href="/_cms/login" class="cms-ab-guest" data-i18n="login"></a>
<a href="/_cms/register" class="cms-ab-guest" data-i18n="register"></a>
<span class="cms-ab-menu cms-ab-authed" style="display:none">
<span class="cms-ab-name" id="cms-ab-name"></span>
<span class="cms-ab-dd">
<a href="` + safeURL + `/creator" data-i18n="creator_center"></a>
<a href="/_cms/subscribe" data-i18n="topup"></a>
<hr>
<button data-i18n="logout" id="cms-ab-logout"></button>
</span>
</span>
<script>(function(){
var I={
zh:{subscribe:"订阅",login:"登录",register:"注册",creator_center:"创作者中心",topup:"充值",logout:"退出登录"},
en:{subscribe:"Subscribe",login:"Log in",register:"Sign up",creator_center:"Creator Studio",topup:"Top up",logout:"Log out"},
ja:{subscribe:"購読",login:"ログイン",register:"新規登録",creator_center:"クリエイターセンター",topup:"チャージ",logout:"ログアウト"},
ko:{subscribe:"구독",login:"로그인",register:"회원가입",creator_center:"크리에이터 센터",topup:"충전",logout:"로그아웃"}
};
var h=document.documentElement,lang=(h.getAttribute("lang")||"zh").toLowerCase().split("-")[0];
var t=I[lang]||I.zh;
var els=document.querySelectorAll("[data-i18n]");
for(var i=0;i<els.length;i++){var k=els[i].getAttribute("data-i18n");if(t[k])els[i].textContent=t[k];}

var tk=(document.cookie.match(/(?:^|;\s*)access_token=([^;]*)/)||[])[1];
if(!tk)return;
var gs=document.querySelectorAll(".cms-ab-guest");for(var i=0;i<gs.length;i++)gs[i].style.display="none";

fetch("/api/v1/users/me",{headers:{"Authorization":"Bearer "+decodeURIComponent(tk)}})
.then(function(r){return r.json()})
.then(function(d){
if(d.code!==0){for(var i=0;i<gs.length;i++)gs[i].style.display="";return;}
document.getElementById("cms-ab-name").textContent=d.data.username||d.data.email||"";
var as=document.querySelectorAll(".cms-ab-authed");for(var i=0;i<as.length;i++)as[i].style.display="";
}).catch(function(){for(var i=0;i<gs.length;i++)gs[i].style.display="";});

document.getElementById("cms-ab-logout").addEventListener("click",function(){
document.cookie="access_token=;path=/;expires=Thu,01 Jan 1970 00:00:00 GMT";
localStorage.removeItem("access_token");localStorage.removeItem("refresh_token");
location.reload();
});
})()</script>
</span>`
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
