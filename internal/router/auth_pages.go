package router

// auth_pages.go — inline login/register HTML pages served on tenant domains.
//
// The platform frontend (Next.js) handles auth for the platform domain.
// For every other tenant domain (subdomain or custom domain), the router
// serves these lightweight pages so visitors can authenticate without
// being redirected away from the creator's site.
//
// Flow:
//   1. Visitor hits a blurred page → JS / CTA sends them to /_cms/login?return_to=URL
//   2. Router serves the inline login form (same domain → no CORS issue)
//   3. Form POSTs to /api/v1/auth/login (proxied to cms-server)
//   4. JS receives the access_token, stores it as a domain cookie + localStorage
//   5. JS redirects to return_to — router reads cookie and serves the full page
//
// Cross-domain relay flow (already-logged-in platform users):
//   1. Platform links to alice.example.com/posts/hello/?_token=JWT
//   2. Router's handleTokenRelay sets a cookie for alice.example.com, then
//      redirects to /posts/hello/ (clean URL, no query params)
//   3. Router processes the redirect normally: reads cookie → checkAccess → serves page

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// serveLoginPage renders an inline login form for tenant domains.
func (r *Router) serveLoginPage(w http.ResponseWriter, req *http.Request, tenant *TenantInfo) {
	returnTo := sanitizeReturnTo(req.URL.Query().Get("return_to"))
	siteName := html.EscapeString(tenant.Slug)
	cookieDomain := r.cookieDomainFor(req.Host) // ".example.com" or ""

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, loginPageHTML, siteName, returnTo, siteName, cookieDomain)
}

// serveRegisterPage renders an inline registration form for tenant domains.
func (r *Router) serveRegisterPage(w http.ResponseWriter, req *http.Request, tenant *TenantInfo) {
	returnTo := sanitizeReturnTo(req.URL.Query().Get("return_to"))
	siteName := html.EscapeString(tenant.Slug)
	cookieDomain := r.cookieDomainFor(req.Host)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, registerPageHTML, siteName, returnTo, siteName, cookieDomain)
}

// cookieDomainFor returns the cookie Domain attribute for the given request host.
// For platform subdomains (alice.example.com when PlatformDomain is example.com)
// it returns ".example.com" so the cookie is shared with all other subdomains.
// For custom domains it returns "" (host-only cookie).
func (r *Router) cookieDomainFor(host string) string {
	host = normalizeHost(host)
	pd := strings.ToLower(strings.TrimSpace(r.cfg.PlatformDomain))
	if pd == "" {
		return ""
	}
	// Subdomain check: host must end with ".platformdomain" and not BE the platform domain
	if strings.HasSuffix(host, "."+pd) && host != pd {
		return "." + pd
	}
	return ""
}

// handleTokenRelay receives a JWT via the ?_token= query parameter, sets it as
// a domain-scoped cookie, and redirects to the same URL without the parameter.
//
// Security: the token is NOT validated here — checkAccess does that on the next
// request. An attacker sending a forged token will receive a blur page (or 403),
// not content. The relay merely allows the token to survive the cross-domain hop
// without relying on localStorage (which is per-origin).
func (r *Router) handleTokenRelay(w http.ResponseWriter, req *http.Request, token string) {
	// Build the redirect URL: same path and query, minus _token.
	q := req.URL.Query()
	q.Del("_token")

	redirectURL := req.URL.Path
	if len(q) > 0 {
		redirectURL += "?" + q.Encode()
	}
	redirectURL = sanitizeReturnTo(redirectURL)

	ttl := 15 * time.Minute
	cookieDomain := r.cookieDomainFor(req.Host)

	// Set the access_token cookie for the current (tenant) domain.
	// Use a short TTL — checkAccess will validate the token on the next request;
	// if it has already expired the backend will reject it and blur will be served.
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    token,
		Domain:   cookieDomain, // ".example.com" for subdomains, "" for custom domains
		Path:     "/",
		Expires:  time.Now().Add(ttl),
		HttpOnly: false, // blur-upgrade JS reads this to detect cookie presence
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, req, redirectURL, http.StatusFound)
}

// sanitizeReturnTo validates a return_to URL; returns "/" if unsafe.
func sanitizeReturnTo(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "/"
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "/"
	}
	// Only allow relative paths or same-scheme absolute URLs (no javascript:)
	if u.IsAbs() && !strings.HasPrefix(u.Scheme, "http") {
		return "/"
	}
	// Disallow open redirects to other hosts — keep only path+query+fragment
	if u.Host != "" {
		return u.RequestURI()
	}
	return raw
}

// serveSubscribePage renders an inline subscription page for tenant domains.
// It fetches the tenant's public visitor plans via JS and displays them.
func (r *Router) serveSubscribePage(w http.ResponseWriter, req *http.Request, tenant *TenantInfo) {
	siteName := html.EscapeString(tenant.Slug)
	cookieDomain := r.cookieDomainFor(req.Host)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, subscribePageHTML, siteName, siteName, cookieDomain)
}

func (r *Router) serveRechargePage(w http.ResponseWriter, req *http.Request, tenant *TenantInfo) {
	siteName := html.EscapeString(tenant.Slug)
	orderNo := strings.TrimSpace(req.URL.Query().Get("order_no"))
	returnTo := sanitizeReturnTo(req.URL.Query().Get("return_to"))
	cookieDomain := r.cookieDomainFor(req.Host)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, rechargePageHTML, siteName, siteName, cookieDomain, orderNo, returnTo)
}

// servePurchasePage renders a minimal purchase handoff page on tenant domains.
func (r *Router) servePurchasePage(w http.ResponseWriter, req *http.Request, tenant *TenantInfo) {
	siteName := html.EscapeString(tenant.Slug)
	contentID := strings.TrimSpace(req.URL.Query().Get("content_id"))
	purchaseID := strings.TrimSpace(req.URL.Query().Get("purchase_id"))
	returnTo := sanitizeReturnTo(req.URL.Query().Get("return_to"))
	cookieDomain := r.cookieDomainFor(req.Host)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, purchasePageHTML, siteName, siteName, cookieDomain, contentID, purchaseID, returnTo)
}

// serveAccountPage renders a minimal account handoff page on tenant domains.
func (r *Router) serveAccountPage(w http.ResponseWriter, req *http.Request, tenant *TenantInfo) {
	siteName := html.EscapeString(tenant.Slug)
	cookieDomain := r.cookieDomainFor(req.Host)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, accountPageHTML, siteName, siteName, cookieDomain)
}

func (r *Router) serveAccountSubscriptionsPage(w http.ResponseWriter, req *http.Request, tenant *TenantInfo) {
	siteName := html.EscapeString(tenant.Slug)
	cookieDomain := r.cookieDomainFor(req.Host)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, subscriptionsPageHTML, siteName, siteName, cookieDomain)
}

func (r *Router) serveAccountPurchasesPage(w http.ResponseWriter, req *http.Request, tenant *TenantInfo) {
	siteName := html.EscapeString(tenant.Slug)
	cookieDomain := r.cookieDomainFor(req.Host)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, purchasesPageHTML, siteName, siteName, cookieDomain)
}

// handleLogout clears auth cookies on the current tenant domain and redirects home.
func (r *Router) handleLogout(w http.ResponseWriter, req *http.Request) {
	cookieDomain := r.cookieDomainFor(req.Host)
	for _, name := range []string{"access_token", "visitor_token"} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Domain:   cookieDomain,
			Path:     "/",
			Expires:  time.Unix(0, 0),
			MaxAge:   -1,
			HttpOnly: false,
			SameSite: http.SameSiteLaxMode,
		})
	}
	http.Redirect(w, req, "/", http.StatusFound)
}

// ─────────────────────────────────────────────────────────────────────────────
// Inline HTML templates
// ─────────────────────────────────────────────────────────────────────────────

// loginPageHTML is a self-contained login page.
// %[1]s = site name (escaped)
// %[2]s = return_to URL (used in href, HTML-safe)
// %[3]s = site name (escaped, second usage)
// %[4]q = cookie domain as a Go-quoted JS string, e.g. ".example.com" or ""
const loginPageHTML = `<!doctype html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>登录 · %[1]s</title>
<style>
*{box-sizing:border-box;margin:0;padding:0}
body{min-height:100vh;display:flex;flex-direction:column;align-items:center;justify-content:center;background:#fff;font-family:charter,Georgia,Cambria,"Times New Roman",serif;color:#292929;padding:1rem;-webkit-font-smoothing:antialiased}
.card{width:100%%;max-width:400px;padding:2rem 0}
h1{font-size:1.75rem;font-weight:700;letter-spacing:-.02em;margin-bottom:8px;text-align:center}
p.sub{color:#6b6b6b;font-size:.95rem;margin-bottom:2rem;text-align:center;line-height:1.5}
label{display:block;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;font-size:.8rem;font-weight:500;margin-bottom:6px;color:#6b6b6b}
input{width:100%%;padding:.7rem 0;border:none;border-bottom:1px solid #e6e6e6;font-family:inherit;font-size:1rem;outline:none;transition:border-color .15s;background:transparent}
input:focus{border-color:#292929}
.field{margin-bottom:1.5rem}
button{width:100%%;padding:.75rem;background:#1a8917;color:#fff;border:none;border-radius:99px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;font-size:.95rem;font-weight:600;cursor:pointer;transition:background .15s;margin-top:.5rem}
button:hover{background:#167014}
button:disabled{background:#999;cursor:not-allowed}
.err{border-left:3px solid #dc2626;padding:.6rem .8rem;color:#dc2626;font-size:.88rem;margin-bottom:1rem;display:none}
.link-row{text-align:center;margin-top:1.5rem;font-size:.88rem;color:#6b6b6b}
.link-row a{color:#1a8917;text-decoration:none;font-weight:500}
.link-row a:hover{text-decoration:underline}
.divider{border-top:1px solid #e6e6e6;margin:2rem 0 0;padding-top:1.5rem}
</style>
</head>
<body>
<div class="card">
  <h1>欢迎回来</h1>
  <p class="sub">登录以访问 <strong>%[1]s</strong> 的完整内容</p>

  <div class="err" id="err"></div>

  <div class="field">
    <label for="email">邮箱</label>
    <input id="email" type="email" placeholder="your@email.com" autocomplete="email" required>
  </div>
  <div class="field">
    <label for="password">密码</label>
    <input id="password" type="password" placeholder="••••••••" autocomplete="current-password" required>
  </div>
  <button id="btn" onclick="doLogin()">登录</button>

  <div class="link-row divider">
    还没有账号？<a href="/_cms/register?return_to=%[2]s">立即注册</a>
  </div>
</div>

<script>
var RETURN_TO = %[2]q;
var COOKIE_DOMAIN = %[4]q; // ".example.com" for subdomains, "" for custom domains

// setAuthCookie sets access_token as a browser cookie.
// When COOKIE_DOMAIN is set (e.g. ".example.com"), the cookie is shared across
// all platform subdomains — a single login works on alice.example.com AND
// bob.example.com without requiring the user to log in again.
function setAuthCookie(token, expiresIn) {
  var exp = new Date(Date.now() + (expiresIn || 900) * 1000).toUTCString();
  var base = 'access_token=' + encodeURIComponent(token) + '; path=/; expires=' + exp + '; SameSite=Lax';
  document.cookie = base + (COOKIE_DOMAIN ? '; domain=' + COOKIE_DOMAIN : '');
}

function doLogin() {
  var email = document.getElementById('email').value.trim();
  var password = document.getElementById('password').value;
  var err = document.getElementById('err');
  var btn = document.getElementById('btn');
  if (!email || !password) { showErr('请填写邮箱和密码'); return; }
  btn.disabled = true; btn.textContent = '登录中…';
  err.style.display = 'none';

  fetch('/api/v1/auth/login', {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({email: email, password: password})
  })
  .then(function(r){ return r.json(); })
  .then(function(d){
    if (d.code !== 0) { showErr(d.message || '登录失败'); btn.disabled=false; btn.textContent='登录'; return; }
    var token = d.data.access_token;
    localStorage.setItem('access_token', token);
    if (d.data.refresh_token) localStorage.setItem('refresh_token', d.data.refresh_token);
    setAuthCookie(token, d.data.expires_in);
    window.location.href = RETURN_TO || '/';
  })
  .catch(function(){ showErr('网络错误，请重试'); btn.disabled=false; btn.textContent='登录'; });
}

function showErr(msg) {
  var el = document.getElementById('err');
  el.textContent = msg; el.style.display = 'block';
}

document.addEventListener('keydown', function(e){ if(e.key==='Enter') doLogin(); });
</script>
</body>
</html>`

// registerPageHTML is a self-contained registration page.
// %[1]s = site name (escaped)
// %[2]s = return_to URL (used in href, HTML-safe)
// %[3]s = site name (escaped, second usage)
// %[4]q = cookie domain as a Go-quoted JS string, e.g. ".example.com" or ""
const registerPageHTML = `<!doctype html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>注册 · %[1]s</title>
<style>
*{box-sizing:border-box;margin:0;padding:0}
body{min-height:100vh;display:flex;flex-direction:column;align-items:center;justify-content:center;background:#fff;font-family:charter,Georgia,Cambria,"Times New Roman",serif;color:#292929;padding:1rem;-webkit-font-smoothing:antialiased}
.card{width:100%%;max-width:400px;padding:2rem 0}
h1{font-size:1.75rem;font-weight:700;letter-spacing:-.02em;margin-bottom:8px;text-align:center}
p.sub{color:#6b6b6b;font-size:.95rem;margin-bottom:2rem;text-align:center;line-height:1.5}
label{display:block;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;font-size:.8rem;font-weight:500;margin-bottom:6px;color:#6b6b6b}
input{width:100%%;padding:.7rem 0;border:none;border-bottom:1px solid #e6e6e6;font-family:inherit;font-size:1rem;outline:none;transition:border-color .15s;background:transparent}
input:focus{border-color:#292929}
.field{margin-bottom:1.5rem}
button{width:100%%;padding:.75rem;background:#1a8917;color:#fff;border:none;border-radius:99px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;font-size:.95rem;font-weight:600;cursor:pointer;transition:background .15s;margin-top:.5rem}
button:hover{background:#167014}
button:disabled{background:#999;cursor:not-allowed}
.err{border-left:3px solid #dc2626;padding:.6rem .8rem;color:#dc2626;font-size:.88rem;margin-bottom:1rem;display:none}
.ok{border-left:3px solid #1a8917;padding:.6rem .8rem;color:#1a8917;font-size:.88rem;margin-bottom:1rem;display:none}
.link-row{text-align:center;margin-top:1.5rem;font-size:.88rem;color:#6b6b6b}
.link-row a{color:#1a8917;text-decoration:none;font-weight:500}
.link-row a:hover{text-decoration:underline}
.divider{border-top:1px solid #e6e6e6;margin:2rem 0 0;padding-top:1.5rem}
</style>
</head>
<body>
<div class="card">
  <h1>创建账号</h1>
  <p class="sub">注册后即可访问 <strong>%[1]s</strong> 的完整内容</p>

  <div class="err" id="err"></div>
  <div class="ok"  id="ok"></div>

  <div class="field">
    <label for="username">用户名</label>
    <input id="username" type="text" placeholder="yourname" autocomplete="username" required>
  </div>
  <div class="field">
    <label for="email">邮箱</label>
    <input id="email" type="email" placeholder="your@email.com" autocomplete="email" required>
  </div>
  <div class="field">
    <label for="password">密码</label>
    <input id="password" type="password" placeholder="至少 8 位" autocomplete="new-password" required>
  </div>
  <button id="btn" onclick="doRegister()">注册</button>

  <div class="link-row divider">
    已有账号？<a href="/_cms/login?return_to=%[2]s">立即登录</a>
  </div>
</div>

<script>
var RETURN_TO = %[2]q;
var COOKIE_DOMAIN = %[4]q;

function setAuthCookie(token, expiresIn) {
  var exp = new Date(Date.now() + (expiresIn || 900) * 1000).toUTCString();
  var base = 'access_token=' + encodeURIComponent(token) + '; path=/; expires=' + exp + '; SameSite=Lax';
  document.cookie = base + (COOKIE_DOMAIN ? '; domain=' + COOKIE_DOMAIN : '');
}

function doRegister() {
  var username = document.getElementById('username').value.trim();
  var email    = document.getElementById('email').value.trim();
  var password = document.getElementById('password').value;
  var btn = document.getElementById('btn');
  var err = document.getElementById('err');
  var ok  = document.getElementById('ok');
  if (!username || !email || !password) { showErr('请填写所有字段'); return; }
  if (password.length < 8) { showErr('密码至少 8 位'); return; }
  btn.disabled = true; btn.textContent = '注册中…';
  err.style.display = 'none'; ok.style.display = 'none';

  fetch('/api/v1/auth/register', {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({username: username, email: email, password: password})
  })
  .then(function(r){ return r.json(); })
  .then(function(d){
    if (d.code !== 0) { showErr(d.message || '注册失败'); btn.disabled=false; btn.textContent='注册'; return; }
    ok.textContent = '注册成功！正在为你登录…'; ok.style.display = 'block';
    return fetch('/api/v1/auth/login', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({email: email, password: password})
    });
  })
  .then(function(r){ return r && r.json(); })
  .then(function(d){
    if (!d || d.code !== 0) { window.location.href = '/_cms/login?return_to=' + encodeURIComponent(RETURN_TO); return; }
    var token = d.data.access_token;
    localStorage.setItem('access_token', token);
    if (d.data.refresh_token) localStorage.setItem('refresh_token', d.data.refresh_token);
    setAuthCookie(token, d.data.expires_in);
    window.location.href = RETURN_TO || '/';
  })
  .catch(function(){ showErr('网络错误，请重试'); btn.disabled=false; btn.textContent='注册'; });
}

function showErr(msg) {
  var el = document.getElementById('err');
  el.textContent = msg; el.style.display = 'block';
}

document.addEventListener('keydown', function(e){ if(e.key==='Enter') doRegister(); });
</script>
</body>
</html>`

// subscribePageHTML is a self-contained subscription page.
// %[1]s = site name (escaped)
// %[2]s = site name (escaped, second usage)
// %[3]q = cookie domain as a Go-quoted JS string
const subscribePageHTML = `<!doctype html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>订阅 · %[1]s</title>
<style>
*{box-sizing:border-box;margin:0;padding:0}
body{min-height:100vh;display:flex;flex-direction:column;align-items:center;background:#fff;font-family:charter,Georgia,Cambria,"Times New Roman",serif;color:#292929;padding:48px 24px;-webkit-font-smoothing:antialiased}
.page{width:100%%;max-width:680px}
h1{font-size:2rem;font-weight:700;letter-spacing:-.02em;text-align:center;margin-bottom:8px}
p.sub{color:#6b6b6b;font-size:.95rem;text-align:center;margin-bottom:40px;line-height:1.5}
.plans{display:grid;gap:20px}
@media(min-width:640px){.plans{grid-template-columns:repeat(auto-fill,minmax(280px,1fr))}}
.plan-card{background:#fff;border:1px solid #e6e6e6;border-radius:4px;padding:28px;transition:border-color .15s}
.plan-card:hover{border-color:#292929}
.plan-name{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;font-size:1rem;font-weight:700;margin-bottom:8px}
.plan-price{font-size:1.75rem;font-weight:700;color:#292929;margin-bottom:12px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif}
.plan-price .cycle{font-size:.8rem;font-weight:400;color:#6b6b6b}
.plan-desc{color:#6b6b6b;font-size:.9rem;line-height:1.6;margin-bottom:20px}
.plan-btn{display:block;width:100%%;padding:.7rem;background:#1a8917;color:#fff;border:none;border-radius:99px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;font-size:.9rem;font-weight:600;cursor:pointer;text-align:center;text-decoration:none;transition:background .15s}
.plan-btn:hover{background:#167014}
.plan-btn:disabled{background:#999;cursor:not-allowed}
.plan-free .plan-price{color:#1a8917}
.empty{text-align:center;padding:48px 0;color:#6b6b6b;font-size:.95rem}
.loading{text-align:center;padding:48px 0;color:#6b6b6b;font-size:.95rem}
.err-msg{border-left:3px solid #dc2626;padding:.6rem .8rem;color:#dc2626;font-size:.88rem;margin-bottom:1rem;display:none}
.status-card{display:none;background:#fff;border:1px solid #ece7df;border-radius:18px;padding:20px;box-shadow:0 8px 24px rgba(0,0,0,.04);margin-bottom:20px}
.status-card h2{margin:0 0 12px;font-size:20px}
.status-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:12px 16px;margin:14px 0}
.status-item{display:flex;flex-direction:column;gap:4px}
.status-item label{font-size:.78rem;color:#6b6b6b;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif}
.status-item strong{font-size:.95rem;color:#222;word-break:break-all}
.sub-status{display:none;margin-top:8px;padding:12px 14px;border-radius:14px;background:#f7f4ee;color:#5f5443;font-size:.88rem;line-height:1.65}
.status-actions{display:flex;gap:12px;flex-wrap:wrap;margin-top:10px}
.status-actions a{display:inline-block;padding:.7rem 1rem;border-radius:999px;text-decoration:none;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;font-size:.88rem;font-weight:600}
.status-actions a.primary{background:#111;color:#fff}
.status-actions a.secondary{border:1px solid #ddd;color:#222;background:#fff}
.login-hint{text-align:center;margin-top:32px;padding-top:24px;border-top:1px solid #e6e6e6;font-size:.88rem;color:#6b6b6b}
.login-hint a{color:#1a8917;text-decoration:none;font-weight:500}
.login-hint a:hover{text-decoration:underline}
</style>
</head>
<body>
<div class="page">
  <h1>订阅 %[1]s</h1>
  <p class="sub">选择适合你的方案，解锁全部内容</p>

  <div class="err-msg" id="err"></div>
  <div class="loading" id="loading">加载方案中…</div>
  <div class="status-card" id="statusCard">
    <h2>订阅订单状态</h2>
    <p class="sub" id="statusHint" style="margin:0 0 12px;text-align:left">正在确认支付状态…</p>
    <div class="status-grid">
      <div class="status-item"><label>订单号</label><strong id="statusOrderNo">-</strong></div>
      <div class="status-item"><label>订单状态</label><strong id="statusOrderState">-</strong></div>
      <div class="status-item"><label>金额</label><strong id="statusAmount">-</strong></div>
      <div class="status-item"><label>创建时间</label><strong id="statusCreatedAt">-</strong></div>
      <div class="status-item"><label>更新时间</label><strong id="statusUpdatedAt">-</strong></div>
      <div class="status-item"><label>支付渠道</label><strong id="statusChannel">-</strong></div>
    </div>
    <div class="sub-status" id="subscriptionStatusBox"></div>
    <div class="status-actions">
      <a class="primary" href="/_cms/account/subscriptions" id="statusPrimaryLink">查看订阅</a>
      <a class="secondary" href="/" id="statusReturnLink">返回内容</a>
    </div>
  </div>
  <div class="plans" id="plans"></div>
  <div class="empty" id="empty" style="display:none">暂无可用的订阅方案</div>

  <div class="login-hint">
    还没有账号？<a href="/_cms/register?return_to=/_cms/subscribe">注册</a> · 已有账号？<a href="/_cms/login?return_to=/_cms/subscribe">登录</a>
  </div>
</div>

<script>
var SITE_SLUG = %[2]q;
var COOKIE_DOMAIN = %[3]q;
var ORDER_NO = (new URLSearchParams(window.location.search)).get('order_no') || '';
var RETURN_TO = (new URLSearchParams(window.location.search)).get('return_to') || '/_cms/account/subscriptions';
var CYCLE_LABELS = {monthly:'月',quarterly:'季',yearly:'年',lifetime:'终身',free:'免费'};
var ORDER_STATUS_LABELS = {pending:'待处理',pending_payment:'待支付',paid:'已支付',failed:'支付失败',cancelled:'已取消',refunded:'已退款'};
var SUBSCRIPTION_STATUS_LABELS = {active:'有效',trialing:'试用中',pending_payment:'待支付',canceled:'已取消',expired:'已过期',grace_period:'宽限期',past_due:'已逾期'};

function getToken() {
  var m = document.cookie.match(/(?:^|;\s*)access_token=([^;]*)/);
  return m ? decodeURIComponent(m[1]) : localStorage.getItem('access_token');
}

function showErr(msg) {
  var el = document.getElementById('err');
  el.textContent = msg; el.style.display = 'block';
}

function showHint(msg) {
  var loading = document.getElementById('loading');
  loading.style.display = 'block';
  loading.textContent = msg;
}

function escHtml(s) {
  var d = document.createElement('div');
  d.textContent = s == null ? '' : String(s);
  return d.innerHTML;
}

function fmtTime(v){
  if(!v) return '—';
  var d = new Date(v);
  if (isNaN(d.getTime())) return escHtml(v);
  return d.toLocaleString('zh-CN');
}

function fmtAmount(order){
  if(!order) return '—';
  var amount = typeof order.amount === 'number' ? order.amount : Number(order.amount || 0);
  var currency = order.currency || 'CNY';
  return '¥' + amount + ' ' + currency;
}

function statusLabel(v){
  return SUBSCRIPTION_STATUS_LABELS[v] || v || '未知';
}

function setStatusActions(primaryHref, primaryText, secondaryHref, secondaryText){
  var primary = document.getElementById('statusPrimaryLink');
  var secondary = document.getElementById('statusReturnLink');
  primary.setAttribute('href', primaryHref || '/_cms/account/subscriptions');
  primary.textContent = primaryText || '查看订阅';
  secondary.setAttribute('href', secondaryHref || RETURN_TO || '/');
  secondary.textContent = secondaryText || '返回内容';
}

function renderOrderStatus(order){
  document.getElementById('statusCard').style.display = 'block';
  document.getElementById('statusOrderNo').textContent = order.order_no || ORDER_NO || '—';
  document.getElementById('statusOrderState').textContent = ORDER_STATUS_LABELS[order.status] || order.status || '未知';
  document.getElementById('statusAmount').textContent = fmtAmount(order);
  document.getElementById('statusCreatedAt').textContent = fmtTime(order.created_at);
  document.getElementById('statusUpdatedAt').textContent = fmtTime(order.updated_at);
  document.getElementById('statusChannel').textContent = order.payment_channel || '—';
  setStatusActions('/_cms/account/subscriptions', '查看订阅', RETURN_TO || '/', '返回内容');
}

function renderSubscriptionConfirmation(sub){
  var box=document.getElementById('subscriptionStatusBox');
  if(!sub){
    box.style.display='none';
    box.textContent='';
    return;
  }
  var plan=sub.plan||{};
  box.style.display='block';
  box.textContent='订阅记录：'+(plan.name||plan.slug||('计划 #'+sub.plan_id))+' · 状态：'+statusLabel(sub.status)+' · 到期时间：'+fmtTime(sub.expires_at);
}

function confirmSubscriptionReady(){
  var token=getToken();
  if(!token){
    return Promise.resolve(false);
  }
  return fetch('/api/v1/my-subscriptions',{headers:{'Authorization':'Bearer '+token}})
    .then(function(r){return r.json();})
    .then(function(d){
      if(!d || d.code!==0){ throw new Error((d&&d.message)||'加载订阅记录失败'); }
      var items=d.data||[];
      var matched=items.find(function(it){
        return it && it.order && it.order.order_no===ORDER_NO;
      });
      if(!matched){
        renderSubscriptionConfirmation(null);
        return false;
      }
      renderSubscriptionConfirmation(matched);
      return matched.status==="active" || matched.status==="trialing" || matched.status==="grace_period" || matched.status==="past_due";
    });
}

function loadOrderStatus() {
  var token = getToken();
  if (!token) {
    window.location.href = '/_cms/login?return_to=' + encodeURIComponent('/_cms/subscribe?order_no=' + encodeURIComponent(ORDER_NO) + '&return_to=' + encodeURIComponent(RETURN_TO));
    return true;
  }
  showHint('正在确认支付状态…');
  document.getElementById('plans').style.display = 'none';
  document.querySelector('.login-hint').style.display = 'none';
  fetch('/api/v1/orders/' + encodeURIComponent(ORDER_NO), {
    headers: {'Authorization': 'Bearer ' + token}
  })
    .then(function(r){ return r.json(); })
    .then(function(d){
      if (!d || d.code !== 0) { throw new Error((d && d.message) || '加载订单状态失败'); }
      var order = d.data || {};
      renderOrderStatus(order);
      if (order.status === 'paid') {
        showHint('支付已完成，正在确认订阅权限…');
        document.getElementById('statusHint').textContent = '支付已完成，正在确认订阅是否已生效。';
        setStatusActions('/_cms/account/subscriptions', '查看订阅', RETURN_TO || '/', '返回内容');
        confirmSubscriptionReady().then(function(ready){
          if(ready){
            document.getElementById('statusHint').textContent = '订阅已生效，正在返回结果页…';
            setTimeout(function(){ window.location.href = RETURN_TO || '/_cms/account/subscriptions'; }, 900);
            return;
          }
          document.getElementById('statusHint').textContent = '支付已完成，订阅记录仍在确认中，页面会自动刷新。';
          setTimeout(loadOrderStatus, 3000);
        }).catch(function(){
          document.getElementById('statusHint').textContent = '支付已完成，但确认订阅状态失败，页面会自动重试。';
          setTimeout(loadOrderStatus, 3000);
        });
        return;
      }
      if (order.status === 'failed' || order.status === 'cancelled') {
        showErr('支付未完成，请重新选择套餐或更换支付方式');
        document.getElementById('statusHint').textContent = '支付未完成，你可以返回重新发起订阅。';
        setStatusActions('/_cms/subscribe', '重新选择套餐', RETURN_TO || '/', '返回内容');
        document.getElementById('loading').style.display = 'none';
        return;
      }
      showHint('订单处理中，页面会自动刷新状态…');
      document.getElementById('statusHint').textContent = '订单处理中，页面会自动刷新状态。';
      setStatusActions('/_cms/account/subscriptions', '查看订阅', RETURN_TO || '/', '返回内容');
      setTimeout(loadOrderStatus, 5000);
    })
    .catch(function(err){
      showErr(err.message || '加载订单状态失败');
      document.getElementById('statusHint').textContent = '加载订单状态失败，请稍后重试。';
      document.getElementById('loading').style.display = 'none';
    });
  return true;
}

function loadPlans() {
  fetch('/api/v1/site/' + encodeURIComponent(SITE_SLUG) + '/plans')
    .then(function(r){ return r.json(); })
    .then(function(d){
      document.getElementById('loading').style.display = 'none';
      var plans = d.data;
      if (!plans || !plans.length) {
        document.getElementById('empty').style.display = 'block';
        return;
      }
      var container = document.getElementById('plans');
      plans.forEach(function(plan){
        var isFree = !plan.price || plan.billing_cycle === 'free';
        var card = document.createElement('div');
        card.className = 'plan-card' + (isFree ? ' plan-free' : '');
        var priceText = isFree ? '免费' : ('¥' + plan.price);
        var cycleText = isFree ? '' : (' <span class="cycle">/ ' + (CYCLE_LABELS[plan.billing_cycle]||plan.billing_cycle) + '</span>');
        card.innerHTML =
          '<div class="plan-name">' + escHtml(plan.name) + '</div>' +
          '<div class="plan-price">' + priceText + cycleText + '</div>' +
          (plan.description ? '<div class="plan-desc">' + escHtml(plan.description) + '</div>' : '') +
          '<button class="plan-btn" onclick="doSubscribe(' + plan.id + ',this)">' + (isFree ? '免费加入' : '立即订阅') + '</button>';
        container.appendChild(card);
      });
    })
    .catch(function(){ document.getElementById('loading').textContent = '加载失败，请刷新重试'; });
}

function doSubscribe(planId, btn) {
  var token = getToken();
  if (!token) {
    window.location.href = '/_cms/login?return_to=/_cms/subscribe';
    return;
  }
  btn.disabled = true; btn.textContent = '处理中…';
  document.getElementById('err').style.display = 'none';

  fetch('/api/v1/site/' + encodeURIComponent(SITE_SLUG) + '/subscribe', {
    method: 'POST',
    headers: {'Content-Type': 'application/json', 'Authorization': 'Bearer ' + token},
    body: JSON.stringify({plan_id: planId, return_to: RETURN_TO})
  })
  .then(function(r){ return r.json(); })
  .then(function(d){
    if (d.code !== 0) {
      showErr(d.message || '订阅失败');
      btn.disabled = false; btn.textContent = '重试';
      return;
    }
    if (d.data && d.data.checkout_url) {
      showHint('订单已创建，正在跳转支付…');
      setTimeout(function(){ window.location.href = d.data.checkout_url; }, 600);
      return;
    }
    if (d.data && d.data.order_no) {
      showHint('订单已创建，正在前往状态页…');
      setTimeout(function(){
        window.location.href = '/_cms/subscribe?order_no=' + encodeURIComponent(d.data.order_no) + '&return_to=' + encodeURIComponent(RETURN_TO);
      }, 600);
      return;
    }
    btn.textContent = '已订阅 ✓';
    btn.style.background = '#16a34a';
    setTimeout(function(){ window.location.href = RETURN_TO || '/_cms/account/subscriptions'; }, 1500);
  })
  .catch(function(){ showErr('网络错误，请重试'); btn.disabled=false; btn.textContent='重试'; });
}

if (!ORDER_NO) {
  loadPlans();
} else {
  document.getElementById('plans').style.display = 'none';
  document.querySelector('.login-hint').style.display = 'none';
  loadOrderStatus();
}
</script>
</body>
</html>`

const simpleRuntimePageHTML = `<!doctype html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%[1]s · %[2]s</title>
<style>
*{box-sizing:border-box}body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:24px;background:#fafaf8;color:#222;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif}
.card{max-width:640px;background:#fff;border:1px solid #ece7df;border-radius:20px;padding:32px;box-shadow:0 12px 40px rgba(0,0,0,.05)}
h1{margin:0 0 12px;font-size:30px;line-height:1.1}
p{margin:0 0 18px;color:#666;line-height:1.65}
a.btn{display:inline-block;padding:12px 18px;border-radius:999px;background:#111;color:#fff;text-decoration:none}
</style>
</head>
<body>
  <main class="card">
    <h1>%[1]s</h1>
    <p>%[3]s</p>
    <a class="btn" href="%[4]s">%[5]s</a>
  </main>
</body>
</html>`

const accountPageHTML = `<!doctype html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>账户中心 · %[1]s</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#fafaf8;color:#222;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif}
.wrap{max-width:920px;margin:0 auto;padding:32px 20px 60px}
.top{display:flex;justify-content:space-between;align-items:center;gap:12px;margin-bottom:28px}
.top h1{margin:0;font-size:30px;line-height:1.1}
.top a{color:#111;text-decoration:none}
.sub{color:#666;margin:8px 0 0}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:16px;margin:24px 0}
.card{background:#fff;border:1px solid #ece7df;border-radius:18px;padding:20px;box-shadow:0 8px 24px rgba(0,0,0,.04)}
.card h2{margin:0 0 10px;font-size:18px}
.num{font-size:34px;line-height:1;font-weight:700}
.muted{color:#666;line-height:1.65}
.identity{display:flex;flex-direction:column;gap:8px}
.identity strong{font-size:18px}
.actions{display:flex;gap:12px;flex-wrap:wrap;margin-top:18px}
a.btn{display:inline-block;padding:12px 18px;border-radius:999px;border:1px solid #ddd;background:#111;color:#fff;text-decoration:none}
a.secondary{background:#fff;color:#111}
.err{background:#fff1f1;color:#a32626;border-radius:14px;padding:14px 16px}
.pending-links{display:flex;flex-direction:column;gap:10px;margin-top:12px}
.pending-links a{color:#111;text-decoration:underline}
</style>
</head>
<body>
<main class="wrap">
  <div class="top">
    <div>
      <h1>账户中心</h1>
      <p class="sub">查看 <strong>%[1]s</strong> 的订阅、购买与当前访问状态。</p>
    </div>
    <a href="/">返回站点</a>
  </div>
  <div id="err" class="err" style="display:none"></div>
  <section class="grid" id="grid">
    <article class="card">
      <h2>当前用户</h2>
      <div class="identity">
        <strong id="meName">-</strong>
        <span class="muted" id="meMeta">正在加载…</span>
        <span class="muted" id="meAccess">正在加载访问状态…</span>
      </div>
    </article>
    <article class="card">
      <h2>有效订阅</h2>
      <div class="num" id="subsCount">-</div>
      <p class="muted" id="subsHint">正在加载…</p>
      <div class="pending-links" id="subsPendingLinks" style="display:none"></div>
      <div class="actions"><a class="btn secondary" href="/_cms/account/subscriptions">查看订阅</a></div>
    </article>
    <article class="card">
      <h2>购买记录</h2>
      <div class="num" id="purchasesCount">-</div>
      <p class="muted" id="purchasesHint">正在加载…</p>
      <div class="pending-links" id="purchasePendingLinks" style="display:none"></div>
      <div class="actions"><a class="btn secondary" href="/_cms/account/purchases">查看购买</a></div>
    </article>
    <article class="card">
      <h2>快捷操作</h2>
      <p class="muted">你可以继续订阅更多套餐，或返回内容页完成单篇购买与解锁。</p>
      <div class="actions">
        <a class="btn" href="/_cms/subscribe">订阅套餐</a>
        <a class="btn secondary" href="/_cms/recharge">充值余额</a>
        <a class="btn secondary" href="/_cms/account" id="refreshAccountBtn">刷新状态</a>
        <a class="btn secondary" href="/_cms/logout">退出登录</a>
      </div>
    </article>
    <article class="card">
      <h2>灵余额</h2>
      <div class="num" id="walletBalance">-</div>
      <p class="muted" id="walletHint">正在加载钱包状态…</p>
      <div class="actions"><a class="btn secondary" href="/_cms/recharge">去充值</a></div>
    </article>
  </section>
</main>
<script>
var SITE_SLUG = %[2]q;
var COOKIE_DOMAIN = %[3]q;
function tokenFromCookie(){var m=document.cookie.match(/(?:^|;\s*)access_token=([^;]*)/);return m?decodeURIComponent(m[1]):"";}
function getToken(){return localStorage.getItem("access_token")||tokenFromCookie()||"";}
function authHeaders(){var token=getToken();return token?{"Authorization":"Bearer "+token}:{ }; }
function ensureLogin(){if(!getToken()){window.location.href="/_cms/login?return_to=/_cms/account";return false;}return true;}
function showErr(msg){var el=document.getElementById("err");el.style.display="block";el.textContent=msg;}
function fmtLing(v){return (v==null?"0":String(v))+" 灵";}
function renderSubs(items){
  items=items||[];
  var active=(items||[]).filter(function(it){return it.status==="active"||it.status==="trialing"||it.status==="grace_period"||it.status==="past_due";});
  var pending=items.filter(function(it){return it.status==="pending_payment" && it.order && it.order.order_no;});
  var pendingWrap=document.getElementById("subsPendingLinks");
  pendingWrap.style.display="none";
  pendingWrap.innerHTML="";
  document.getElementById("subsCount").textContent=String(active.length);
  if(active.length>0){
    var first=active[0], plan=first.plan||{};
    document.getElementById("subsHint").textContent="当前有效套餐："+(plan.name||plan.slug||("计划 #"+first.plan_id));
  }else if(pending.length>0){
    document.getElementById("subsHint").innerHTML='有 '+pending.length+' 笔订阅待支付。<a href="/_cms/subscribe?order_no='+esc(pending[0].order.order_no)+'" style="color:#111;text-decoration:underline">查看状态</a>';
    pendingWrap.style.display="flex";
    pendingWrap.innerHTML=pending.slice(0,3).map(function(it){
      var plan=it.plan||{};
      return '<a href="/_cms/subscribe?order_no='+esc(it.order.order_no)+'">待支付订阅：'+esc(plan.name||plan.slug||("计划 #"+it.plan_id))+' · '+esc(it.order.order_no)+'</a>';
    }).join('');
  }else{
    document.getElementById("subsHint").textContent="当前没有有效订阅。";
  }
}
function renderPurchases(items){
  items=items||[];
  var pending=items.filter(function(it){return it.status==="pending_payment" && it.id;});
  var pendingWrap=document.getElementById("purchasePendingLinks");
  pendingWrap.style.display="none";
  pendingWrap.innerHTML="";
  document.getElementById("purchasesCount").textContent=String(items.length);
  if(items.length>0){
    if(pending.length>0){
      var firstPending=pending[0];
      document.getElementById("purchasesHint").innerHTML='有 '+pending.length+' 笔购买待支付。<a href="/_cms/purchase?purchase_id='+esc(firstPending.id)+'&content_id='+esc(firstPending.content_id||"")+'" style="color:#111;text-decoration:underline">查看状态</a>';
      pendingWrap.style.display="flex";
      pendingWrap.innerHTML=pending.slice(0,3).map(function(it){
        return '<a href="/_cms/purchase?purchase_id='+esc(it.id)+'&content_id='+esc(it.content_id||"")+'">待支付购买：'+esc(it.title||it.content_slug||("内容 #"+it.content_id))+'</a>';
      }).join('');
      return;
    }
    document.getElementById("purchasesHint").textContent="最近购买："+(items[0].title||items[0].content_slug||("内容 #"+items[0].content_id));
  }else{
    document.getElementById("purchasesHint").textContent="当前没有单篇购买记录。";
  }
}
function renderMe(me, access){
  me=me||{};
  access=access||{};
  var name=me.display_name||me.username||me.email||("用户 #"+(me.id||""));
  document.getElementById("meName").textContent=name;
  document.getElementById("meMeta").textContent=(me.email||"未设置邮箱")+(me.username?(" · @"+me.username):"");
  var accessParts=[];
  if(access.has_recurring) accessParts.push("有订阅");
  if(access.has_one_time) accessParts.push("有一次性权限");
  if(access.tier) accessParts.push("Tier: "+access.tier);
  if(typeof access.remaining_days==="number" && access.remaining_days>=0) accessParts.push("剩余 "+access.remaining_days+" 天");
  document.getElementById("meAccess").textContent=accessParts.length?accessParts.join(" · "):"当前没有平台订阅访问加成";
}
function renderWallet(payload){
  var wallet=(payload&&payload.wallet)||{};
  var config=(payload&&payload.config)||{};
  document.getElementById("walletBalance").textContent=fmtLing(wallet.balance||0);
  var parts=[];
  if(config.min_recharge){parts.push("最低充值 "+config.min_recharge+" 灵");}
  if(config.max_recharge){parts.push("最高充值 "+config.max_recharge+" 灵");}
  if(config.exchange_rate){parts.push("汇率 "+config.exchange_rate);}
  document.getElementById("walletHint").textContent=parts.length?parts.join(" · "):"可用于灵支付、订阅与单篇购买等场景。";
}
function loadData(){
  if(!ensureLogin())return;
  Promise.all([
    fetch("/api/v1/users/me",{headers:authHeaders()}).then(function(r){return r.json();}),
    fetch("/api/v1/subscriptions/me/access",{headers:authHeaders()}).then(function(r){return r.json();}),
    fetch("/api/v1/my-subscriptions",{headers:authHeaders()}).then(function(r){return r.json();}),
    fetch("/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/purchases",{headers:authHeaders()}).then(function(r){return r.json();}),
    fetch("/api/v1/wallet/me",{headers:authHeaders()}).then(function(r){return r.json();})
  ]).then(function(rs){
    var me=rs[0], access=rs[1], subs=rs[2], buys=rs[3], wallet=rs[4];
    if(!me||me.code!==0) throw new Error((me&&me.message)||"加载用户信息失败");
    if(!access||access.code!==0) throw new Error((access&&access.message)||"加载访问状态失败");
    if(!subs||subs.code!==0) throw new Error((subs&&subs.message)||"加载订阅失败");
    if(!buys||buys.code!==0) throw new Error((buys&&buys.message)||"加载购买记录失败");
    if(!wallet||wallet.code!==0) throw new Error((wallet&&wallet.message)||"加载钱包状态失败");
    renderMe(me.data||{}, access.data||{});
    renderSubs(subs.data||[]);
    renderPurchases(buys.data||[]);
    renderWallet(wallet.data||{});
  }).catch(function(err){
    showErr(err.message||"加载账户数据失败");
  });
}
loadData();
</script>
</body>
</html>`

const subscriptionsPageHTML = `<!doctype html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>我的订阅 · %[1]s</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#fafaf8;color:#222;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif}
.wrap{max-width:880px;margin:0 auto;padding:32px 20px 60px}
.top{display:flex;justify-content:space-between;align-items:center;gap:12px;margin-bottom:28px}
.top h1{margin:0;font-size:30px;line-height:1.1}
.top a{color:#111;text-decoration:none}
.sub{color:#666;margin:8px 0 0}
.list{display:grid;gap:16px}
.card{background:#fff;border:1px solid #ece7df;border-radius:18px;padding:20px;box-shadow:0 8px 24px rgba(0,0,0,.04)}
.meta{display:flex;gap:12px;flex-wrap:wrap;color:#666;font-size:14px;margin-top:8px}
.status{display:inline-flex;padding:4px 10px;border-radius:999px;background:#f3f1ea;color:#6a5f4b;font-size:12px}
.actions{margin-top:16px;display:flex;gap:10px;flex-wrap:wrap}
button,a.btn{display:inline-block;padding:10px 14px;border-radius:999px;border:1px solid #ddd;background:#111;color:#fff;text-decoration:none;cursor:pointer}
button.secondary,a.secondary{background:#fff;color:#111}
.empty,.err{background:#fff;border:1px dashed #d8d0c4;border-radius:18px;padding:24px;color:#666}
</style>
</head>
<body>
<main class="wrap">
  <div class="top">
    <div>
      <h1>我的订阅</h1>
      <p class="sub">查看 <strong>%[1]s</strong> 的当前订阅、状态与续费入口。</p>
    </div>
    <a href="/_cms/account">返回账户</a>
  </div>
  <div class="list" id="list"><div class="empty">正在加载订阅记录…</div></div>
</main>
<script>
var SITE_SLUG = %[2]q;
var COOKIE_DOMAIN = %[3]q;
function tokenFromCookie(){var m=document.cookie.match(/(?:^|;\s*)access_token=([^;]*)/);return m?decodeURIComponent(m[1]):"";}
function getToken(){return localStorage.getItem("access_token")||tokenFromCookie()||"";}
function authHeaders(){var token=getToken();return token?{"Authorization":"Bearer "+token}:{ }; }
function ensureLogin(){if(!getToken()){window.location.href="/_cms/login?return_to=/_cms/account/subscriptions";return false;}return true;}
function fmtDate(v){if(!v)return "—";var d=new Date(v);if(isNaN(d.getTime()))return v;return d.toLocaleString();}
function esc(v){return String(v==null?"":v).replace(/[&<>"]/g,function(s){return({"&":"&amp;","<":"&lt;",">":"&gt;","\"":"&quot;"})[s];});}
function statusLabel(v){var m={active:"有效",trialing:"试用中",pending_payment:"待支付",canceled:"已取消",expired:"已过期",grace_period:"宽限期",past_due:"已逾期"};return m[v]||v||"未知";}
function renderList(items){
  var el=document.getElementById("list");
  if(!items||!items.length){
    el.innerHTML='<div class="empty">你还没有订阅记录。<div style="margin-top:14px"><a class="btn" href="/_cms/subscribe">去订阅</a></div></div>';
    return;
  }
  el.innerHTML=items.map(function(item){
    var plan=item.plan||{};
    var canCancel=item.status==="active"||item.status==="trialing"||item.status==="grace_period"||item.status==="past_due";
    var canResume=!!item.cancel_at_period_end && canCancel;
    var canRenew=item.status==="active"||item.status==="trialing"||item.status==="grace_period"||item.status==="past_due";
    var statusText=statusLabel(item.status);
    if(item.auto_renew && canRenew){statusText+=" · 自动续费";}
    if(item.cancel_at_period_end && (item.status==="active"||item.status==="trialing"||item.status==="grace_period"||item.status==="past_due")){statusText+="（到期取消）";}
    var order=item.order||{};
    var pendingLink=(item.status==="pending_payment"&&order.order_no)
      ? '<a class="btn secondary" href="/_cms/subscribe?order_no='+esc(order.order_no)+'">查看状态</a>'
      : '';
    return '<section class="card">'+
      '<div class="status">'+esc(statusText)+'</div>'+
      '<h2 style="margin:12px 0 0;font-size:22px">'+esc(plan.name||plan.slug||("计划 #"+item.plan_id))+'</h2>'+
      '<div class="meta">'+
        '<span>计费周期：'+esc(plan.billing_cycle||"—")+'</span>'+
        '<span>开始时间：'+esc(fmtDate(item.started_at))+'</span>'+
        '<span>到期时间：'+esc(fmtDate(item.expires_at))+'</span>'+
        (order.order_no?'<span>订单号：'+esc(order.order_no)+'</span>':'')+
        (order.payment_channel?'<span>支付渠道：'+esc(order.payment_channel)+'</span>':'')+
      '</div>'+
      '<div class="actions">'+
        '<a class="btn secondary" href="/_cms/subscribe">查看更多套餐</a>'+
        pendingLink+
        (item.status!=="pending_payment"?'<button class="secondary" data-portal-id="'+esc(item.id)+'">账单/发票</button>':'')+
        (canCancel?'<button class="secondary" data-cancel-id="'+esc(item.id)+'">取消订阅</button>':'')+
        (canResume?'<button class="secondary" data-resume-id="'+esc(item.id)+'">恢复订阅</button>':'')+
        (canRenew?'<button class="secondary" data-autorenew-id="'+esc(item.id)+'" data-autorenew="'+(item.auto_renew?'0':'1')+'">'+(item.auto_renew?'关闭自动续费':'开启自动续费')+'</button>':'')+
      '</div>'+
    '</section>';
  }).join("");
  Array.prototype.forEach.call(document.querySelectorAll("[data-cancel-id]"),function(btn){
    btn.addEventListener("click",function(){
      var id=btn.getAttribute("data-cancel-id");
      btn.disabled=true;btn.textContent="处理中…";
      fetch("/api/v1/my-subscriptions/"+encodeURIComponent(id)+"/cancel",{method:"POST",headers:authHeaders()})
      .then(function(r){return r.json();})
      .then(function(d){
        if(!d||d.code!==0){throw new Error((d&&d.message)||"取消失败");}
        loadData();
      })
      .catch(function(err){btn.disabled=false;btn.textContent="取消订阅";alert(err.message||"取消失败");});
    });
  });
  Array.prototype.forEach.call(document.querySelectorAll("[data-autorenew-id]"),function(btn){
    btn.addEventListener("click",function(){
      var id=btn.getAttribute("data-autorenew-id");
      var next=btn.getAttribute("data-autorenew")==="1";
      btn.disabled=true;
      var headers=Object.assign({"Content-Type":"application/json"},authHeaders());
      fetch("/api/v1/my-subscriptions/"+encodeURIComponent(id)+"/auto-renew",{method:"POST",headers:headers,body:JSON.stringify({enabled:next})})
      .then(function(r){return r.json();})
      .then(function(d){if(!d||d.code!==0){throw new Error((d&&d.message)||"操作失败");}loadData();})
      .catch(function(err){btn.disabled=false;alert(err.message||"操作失败");});
    });
  });
  Array.prototype.forEach.call(document.querySelectorAll("[data-portal-id]"),function(btn){
    btn.addEventListener("click",function(){
      btn.disabled=true;btn.textContent="打开中…";
      fetch("/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/billing-portal",{method:"POST",headers:authHeaders()})
      .then(function(r){return r.json();})
      .then(function(d){
        if(!d||d.code!==0||!d.data||!d.data.url){throw new Error((d&&d.message)||"打开账单门户失败");}
        window.location.href=d.data.url;
      })
      .catch(function(err){btn.disabled=false;btn.textContent="账单/发票";alert(err.message||"打开账单门户失败");});
    });
  });
  Array.prototype.forEach.call(document.querySelectorAll("[data-resume-id]"),function(btn){
    btn.addEventListener("click",function(){
      var id=btn.getAttribute("data-resume-id");
      btn.disabled=true;btn.textContent="处理中…";
      fetch("/api/v1/my-subscriptions/"+encodeURIComponent(id)+"/resume",{method:"POST",headers:authHeaders()})
      .then(function(r){return r.json();})
      .then(function(d){
        if(!d||d.code!==0){throw new Error((d&&d.message)||"恢复失败");}
        loadData();
      })
      .catch(function(err){btn.disabled=false;btn.textContent="恢复订阅";alert(err.message||"恢复失败");});
    });
  });
}
function loadData(){
  if(!ensureLogin())return;
  fetch("/api/v1/my-subscriptions",{headers:authHeaders()})
  .then(function(r){return r.json();})
  .then(function(d){
    if(!d||d.code!==0){throw new Error((d&&d.message)||"加载订阅失败");}
    renderList(d.data||[]);
  })
  .catch(function(err){
    document.getElementById("list").innerHTML='<div class="err">'+esc(err.message||"加载订阅失败")+'</div>';
  });
}
loadData();
</script>
</body>
</html>`

const rechargePageHTML = `<!doctype html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>充值余额 · %[1]s</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#fafaf8;color:#222;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif}
.wrap{max-width:760px;margin:0 auto;padding:32px 20px 60px}
.card{background:#fff;border:1px solid #ece7df;border-radius:18px;padding:24px;box-shadow:0 8px 24px rgba(0,0,0,.04)}
h1{margin:0 0 10px;font-size:30px;line-height:1.1}
.sub{color:#666;margin:0 0 22px;line-height:1.7}
.meta{display:grid;gap:10px;margin-bottom:18px;color:#444}
.row{display:grid;gap:8px;margin-top:16px}
label{font-size:14px;color:#666}
input,select{width:100%%;padding:12px 14px;border:1px solid #ddd;border-radius:12px;background:#fff;color:#111}
.actions{display:flex;gap:12px;flex-wrap:wrap;margin-top:18px}
button,a.btn{display:inline-block;padding:12px 18px;border-radius:999px;border:1px solid #ddd;background:#111;color:#fff;text-decoration:none;cursor:pointer}
button.secondary,a.secondary{background:#fff;color:#111}
.err,.hint{margin-top:16px;padding:14px 16px;border-radius:14px}
.err{background:#fff1f1;color:#a32626}
.hint{background:#f3f1ea;color:#6a5f4b}
</style>
</head>
<body>
<main class="wrap">
  <div class="card">
    <h1>充值余额</h1>
    <p class="sub">为当前账号充值灵余额，可用于灵支付、订阅与单篇购买等场景。</p>
    <div class="meta" id="meta"><span>正在加载钱包配置…</span></div>
    <div class="row">
      <label for="lingAmount">充值灵数量</label>
      <input id="lingAmount" type="number" min="1" step="1" value="100">
    </div>
    <div class="row">
      <label for="channel">支付方式</label>
      <select id="channel">
        <option value="stripe">Stripe</option>
        <option value="paypal">PayPal</option>
      </select>
    </div>
    <div class="actions">
      <button id="payBtn">发起充值</button>
      <a class="btn secondary" href="%[5]s">返回</a>
      <a class="btn secondary" href="/_cms/account">账户中心</a>
    </div>
    <div class="hint" id="hint" style="display:none"></div>
    <div class="err" id="err" style="display:none"></div>
  </div>
</main>
<script>
var SITE_SLUG = %[2]q;
var COOKIE_DOMAIN = %[3]q;
var ORDER_NO = %[4]q;
var RETURN_TO = %[5]q;
function tokenFromCookie(){var m=document.cookie.match(/(?:^|;\\s*)access_token=([^;]*)/);return m?decodeURIComponent(m[1]):"";}
function getToken(){return localStorage.getItem("access_token")||tokenFromCookie()||"";}
function authHeaders(){var token=getToken();return token?{"Authorization":"Bearer "+token}:{ }; }
function ensureLogin(){if(!getToken()){window.location.href="/_cms/login?return_to="+encodeURIComponent(location.pathname+location.search);return false;}return true;}
function showErr(msg){var el=document.getElementById("err");el.style.display="block";el.textContent=msg;}
function showHint(msg){var el=document.getElementById("hint");el.style.display="block";el.textContent=msg;}
function hideMessages(){document.getElementById("err").style.display="none";document.getElementById("hint").style.display="none";}
function esc(v){return String(v==null?"":v).replace(/[&<>"]/g,function(s){return({"&":"&amp;","<":"&lt;",">":"&gt;","\"":"&quot;"})[s];});}
function fmtDate(v){if(!v)return "—";var d=new Date(v);if(isNaN(d.getTime()))return v;return d.toLocaleString();}
function renderConfig(walletResp, cfgResp){
  var wallet=(walletResp&&walletResp.wallet)||{}, cfg=cfgResp||{};
  var parts=[
    "当前余额："+esc(wallet.balance||0)+" 灵",
    "汇率："+esc(cfg.exchange_rate||"1"),
    "最低充值："+esc(cfg.min_recharge||"—")+" 灵",
    "最高充值："+esc(cfg.max_recharge||"—")+" 灵"
  ];
  document.getElementById("meta").innerHTML=parts.map(function(it){return "<span>"+it+"</span>";}).join("");
  if(cfg.min_recharge){document.getElementById("lingAmount").value=cfg.min_recharge;}
}
function renderOrderStatus(item){
  document.getElementById("meta").innerHTML=
    "<span>订单号："+esc(item.order_no||ORDER_NO)+"</span>"+
    "<span>状态："+esc(item.status||"pending")+"</span>"+
    "<span>充值灵："+esc(item.ling_amount||"—")+" 灵</span>"+
    "<span>金额："+esc(item.fiat_amount||"—")+" "+esc(item.fiat_currency||"CNY")+"</span>"+
    "<span>支付渠道："+esc(item.payment_channel||"—")+"</span>"+
    "<span>创建时间："+esc(fmtDate(item.created_at))+"</span>"+
    "<span>支付时间："+esc(fmtDate(item.paid_at))+"</span>";
  var btn=document.getElementById("payBtn");
  if(item.status==="paid"){
    btn.disabled=true;btn.textContent="已充值";
    showHint("充值已完成，正在返回。");
    setTimeout(function(){window.location.href=RETURN_TO||"/_cms/account";}, 800);
    return;
  }
  btn.disabled=true;btn.textContent="处理中";
  showHint("充值订单仍在处理中，页面会自动刷新状态。");
  setTimeout(loadOrderStatus, 5000);
}
function loadOrderStatus(){
  if(!ORDER_NO){return false;}
  if(!ensureLogin())return true;
  hideMessages();
  fetch("/api/v1/wallet/recharge/"+encodeURIComponent(ORDER_NO),{headers:authHeaders()})
  .then(function(r){return r.json();})
  .then(function(d){
    if(!d||d.code!==0){throw new Error((d&&d.message)||"加载充值状态失败");}
    renderOrderStatus(d.data||{});
  })
  .catch(function(err){showErr(err.message||"加载充值状态失败");});
  return true;
}
function loadConfig(){
  if(!ensureLogin())return;
  hideMessages();
  Promise.all([
    fetch("/api/v1/wallet/me",{headers:authHeaders()}).then(function(r){return r.json();}),
    fetch("/api/v1/wallet/config",{headers:authHeaders()}).then(function(r){return r.json();})
  ]).then(function(rs){
    var wallet=rs[0], cfg=rs[1];
    if(!wallet||wallet.code!==0){throw new Error((wallet&&wallet.message)||"加载钱包状态失败");}
    if(!cfg||cfg.code!==0){throw new Error((cfg&&cfg.message)||"加载充值配置失败");}
    renderConfig(wallet.data||{}, cfg.data||{});
    document.getElementById("payBtn").disabled=false;
    document.getElementById("payBtn").textContent="发起充值";
  }).catch(function(err){
    showErr(err.message||"加载充值配置失败");
  });
}
document.getElementById("payBtn").addEventListener("click",function(){
  if(!ensureLogin())return;
  hideMessages();
  var btn=this;
  var ling=parseInt(document.getElementById("lingAmount").value||"0",10);
  var channel=document.getElementById("channel").value||"stripe";
  if(!(ling>0)){showErr("请输入有效的充值数量");return;}
  btn.disabled=true;btn.textContent="处理中…";
  fetch("/api/v1/wallet/recharge",{
    method:"POST",
    headers:Object.assign({"Content-Type":"application/json"},authHeaders()),
    body:JSON.stringify({ling_amount:ling,payment_channel:channel,return_url:location.origin+"/_cms/recharge?return_to="+encodeURIComponent(RETURN_TO||"/_cms/account")})
  })
  .then(function(r){return r.json();})
  .then(function(d){
    if(!d||d.code!==0){throw new Error((d&&d.message)||"创建充值订单失败");}
    var data=d.data||{};
    if(data.checkout_url){
      showHint("充值订单已创建，正在跳转支付。");
      setTimeout(function(){window.location.href=data.checkout_url;}, 600);
      return;
    }
    if(data.order_no){
      var next="/_cms/recharge?order_no="+encodeURIComponent(data.order_no)+"&return_to="+encodeURIComponent(RETURN_TO||"/_cms/account");
      showHint("充值订单已创建，正在前往状态页。");
      setTimeout(function(){window.location.href=next;}, 600);
      return;
    }
    showHint("充值订单已创建。");
  })
  .catch(function(err){
    btn.disabled=false;btn.textContent="发起充值";
    showErr(err.message||"创建充值订单失败");
  });
});
if(!loadOrderStatus()){loadConfig();}
</script>
</body>
</html>`

const purchasePageHTML = `<!doctype html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>购买解锁 · %[1]s</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#fafaf8;color:#222;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif}
.wrap{max-width:760px;margin:0 auto;padding:32px 20px 60px}
.card{background:#fff;border:1px solid #ece7df;border-radius:18px;padding:24px;box-shadow:0 8px 24px rgba(0,0,0,.04)}
h1{margin:0 0 10px;font-size:30px;line-height:1.1}
.sub{color:#666;margin:0 0 22px;line-height:1.7}
.meta{display:grid;gap:10px;margin-bottom:18px;color:#444}
.actions{display:flex;gap:12px;flex-wrap:wrap;margin-top:18px}
button,a.btn{display:inline-block;padding:12px 18px;border-radius:999px;border:1px solid #ddd;background:#111;color:#fff;text-decoration:none;cursor:pointer}
button.secondary,a.secondary{background:#fff;color:#111}
.err,.hint{margin-top:16px;padding:14px 16px;border-radius:14px}
.err{background:#fff1f1;color:#a32626}
.hint{background:#f3f1ea;color:#6a5f4b}
</style>
</head>
<body>
<main class="wrap">
  <div class="card">
    <h1>购买解锁</h1>
    <p class="sub">为当前内容完成单篇购买后，这个站点会直接接管解锁与回跳。</p>
    <div class="meta" id="meta">
      <span>正在加载内容价格…</span>
    </div>
    <div class="actions">
      <button id="buyBtn" disabled>购买中…</button>
      <a class="btn secondary" href="%[5]s" id="backBtn">返回内容</a>
      <a class="btn secondary" href="/_cms/account/purchases">购买记录</a>
    </div>
    <div class="hint" id="hint" style="display:none"></div>
    <div class="err" id="err" style="display:none"></div>
  </div>
</main>
<script>
var SITE_SLUG = %[2]q;
var COOKIE_DOMAIN = %[3]q;
var CONTENT_ID = %[4]q;
var PURCHASE_ID = %[5]q;
var RETURN_TO = %[6]q;
function tokenFromCookie(){var m=document.cookie.match(/(?:^|;\\s*)access_token=([^;]*)/);return m?decodeURIComponent(m[1]):"";}
function getToken(){return localStorage.getItem("access_token")||tokenFromCookie()||"";}
function authHeaders(){var token=getToken();return token?{"Authorization":"Bearer "+token}:{ }; }
function showErr(msg){var el=document.getElementById("err");el.style.display="block";el.textContent=msg;}
function showHint(msg){var el=document.getElementById("hint");el.style.display="block";el.textContent=msg;}
function esc(v){return String(v==null?"":v).replace(/[&<>"]/g,function(s){return({"&":"&amp;","<":"&lt;",">":"&gt;","\"":"&quot;"})[s];});}
function fmtPrice(v,c){if(v==null||v==="")return "未开放单篇购买";return esc(v)+" "+esc(c||"CNY");}
function fmtDate(v){if(!v)return "—";var d=new Date(v);if(isNaN(d.getTime()))return v;return d.toLocaleString();}
function ensureLogin(){if(!getToken()){window.location.href="/_cms/login?return_to="+encodeURIComponent(location.pathname+location.search);return false;}return true;}
function renderPurchaseRecord(item){
  item=item||{};
  document.getElementById("meta").innerHTML=
    "<span>购买记录 ID："+esc(item.id||PURCHASE_ID)+"</span>"+
    "<span>订单 ID："+esc(item.order_id||"—")+"</span>"+
    "<span>订单号："+esc(item.order_no||"—")+"</span>"+
    "<span>订单状态："+esc(item.order_status||item.status||"—")+"</span>"+
    "<span>内容："+esc(item.title||item.content_slug||("内容 #"+item.content_id))+"</span>"+
    "<span>金额："+fmtPrice(item.amount,item.currency)+"</span>"+
    "<span>状态："+esc(item.status||"unknown")+"</span>"+
    "<span>购买时间："+esc(fmtDate(item.purchased_at))+"</span>"+
    "<span>创建时间："+esc(fmtDate(item.created_at))+"</span>";
  if(item.status==="completed"){
    document.getElementById("buyBtn").disabled=true;
    document.getElementById("buyBtn").textContent="已完成";
    showHint("这笔购买已完成，你可以返回内容页查看完整内容。");
    return;
  }
  if(item.order_status==="paid"){
    document.getElementById("buyBtn").disabled=true;
    document.getElementById("buyBtn").textContent="确认中";
    showHint("支付已完成，系统正在确认解锁状态，页面会自动刷新。");
    setTimeout(function(){ loadPurchaseDetail(); }, 3000);
    return;
  }
  if(item.order_status==="failed" || item.order_status==="cancelled"){
    document.getElementById("buyBtn").disabled=false;
    document.getElementById("buyBtn").textContent="重新购买";
    showHint("这笔订单未完成，你可以重新发起购买。");
    return;
  }
  document.getElementById("buyBtn").disabled=true;
  document.getElementById("buyBtn").textContent="待支付";
  showHint("这笔购买仍在处理中，页面会自动刷新状态。你也可以稍后回到购买记录查看最新状态。");
  setTimeout(function(){ loadPurchaseDetail(); }, 5000);
}
function loadPurchaseDetail(){
  if(!PURCHASE_ID){
    return false;
  }
  if(!ensureLogin())return true;
  fetch("/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/purchases/"+encodeURIComponent(PURCHASE_ID),{headers:authHeaders()})
  .then(function(r){return r.json();})
  .then(function(d){
    if(!d||d.code!==0){throw new Error((d&&d.message)||"加载购买状态失败");}
    renderPurchaseRecord(d.data||{});
  })
  .catch(function(err){
    showErr(err.message||"加载购买状态失败");
    document.getElementById("buyBtn").disabled=true;
  });
  return true;
}
function loadPrice(){
  if(!CONTENT_ID){
    document.getElementById("meta").innerHTML="<span>当前页面缺少 content_id，无法发起单篇购买。</span>";
    document.getElementById("buyBtn").disabled=true;
    return;
  }
  var priceReq=fetch("/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/content/"+encodeURIComponent(CONTENT_ID)+"/price").then(function(r){return r.json();});
  var purchasedReq=getToken()?fetch("/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/content/"+encodeURIComponent(CONTENT_ID)+"/purchased",{headers:authHeaders()}).then(function(r){return r.json();}):Promise.resolve(null);
  Promise.all([priceReq,purchasedReq])
  .then(function(rs){
    var d=rs[0], purchased=rs[1];
    if(!d||d.code!==0){throw new Error((d&&d.message)||"加载价格失败");}
    var item=d.data||{};
    document.getElementById("meta").innerHTML=
      "<span>内容 ID："+esc(item.content_id||CONTENT_ID)+"</span>"+
      "<span>价格："+fmtPrice(item.single_price,item.single_currency)+"</span>";
    if(purchased&&purchased.code===0&&purchased.data&&purchased.data.purchased){
      document.getElementById("buyBtn").disabled=true;
      document.getElementById("buyBtn").textContent="已购买";
      showHint("你已经购买过这篇内容，点击返回即可查看完整内容。");
      return;
    }
    if(!item.purchasable){
      document.getElementById("buyBtn").disabled=true;
      showHint("这篇内容当前未开放单篇购买，请改用订阅解锁。");
      return;
    }
    document.getElementById("buyBtn").disabled=false;
    document.getElementById("buyBtn").textContent="确认购买";
  })
  .catch(function(err){
    showErr(err.message||"加载价格失败");
    document.getElementById("buyBtn").disabled=true;
  });
}
document.getElementById("buyBtn").addEventListener("click",function(){
  if(!ensureLogin())return;
  var btn=this;
  btn.disabled=true;btn.textContent="处理中…";
  fetch("/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/content/"+encodeURIComponent(CONTENT_ID)+"/purchase",{
    method:"POST",
    headers:authHeaders()
  })
  .then(function(r){return r.json();})
  .then(function(d){
    if(!d){throw new Error("购买失败");}
    if(d.code===40200){
      var need=(d.data&&d.data.required_ling)||"";
      var rechargeURL="/_cms/recharge?return_to="+encodeURIComponent(location.pathname+location.search);
      if(need){ rechargeURL += "&ling_amount="+encodeURIComponent(need); }
      showHint((d.message||"灵余额不足") + "，正在前往充值。");
      setTimeout(function(){window.location.href=rechargeURL;}, 700);
      return;
    }
    if(d.code!==0){throw new Error(d.message||"购买失败");}
    var data=d.data||{};
    if(data.checkout_url){
      showHint("订单已创建，正在跳转支付。");
      setTimeout(function(){window.location.href=data.checkout_url;}, 600);
      return;
    }
    if(data.status==="pending_payment"){
      if(data.purchase_id){
        var detailURL="/_cms/purchase?purchase_id="+encodeURIComponent(data.purchase_id);
        if(CONTENT_ID){ detailURL += "&content_id="+encodeURIComponent(CONTENT_ID); }
        if(RETURN_TO){ detailURL += "&return_to="+encodeURIComponent(RETURN_TO); }
        showHint("订单已创建，等待支付完成。正在前往状态页。");
        setTimeout(function(){window.location.href=detailURL;}, 700);
        return;
      }
      showHint("订单已创建，等待支付完成。你可以稍后在购买记录里查看状态。");
      setTimeout(function(){window.location.href="/_cms/account/purchases";}, 900);
      return;
    }
    showHint(data.already_purchased?"你已经购买过这篇内容，正在返回。":"购买成功，正在返回内容页。");
    setTimeout(function(){window.location.href=RETURN_TO||"/";}, 800);
  })
  .catch(function(err){
    btn.disabled=false;btn.textContent="确认购买";
    showErr(err.message||"购买失败");
  });
});
if(!loadPurchaseDetail()){
  loadPrice();
}
</script>
</body>
</html>`

const purchasesPageHTML = `<!doctype html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>购买记录 · %[1]s</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#fafaf8;color:#222;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif}
.wrap{max-width:880px;margin:0 auto;padding:32px 20px 60px}
.top{display:flex;justify-content:space-between;align-items:center;gap:12px;margin-bottom:28px}
.top h1{margin:0;font-size:30px;line-height:1.1}
.top a{color:#111;text-decoration:none}
.sub{color:#666;margin:8px 0 0}
.list{display:grid;gap:16px}
.card{background:#fff;border:1px solid #ece7df;border-radius:18px;padding:20px;box-shadow:0 8px 24px rgba(0,0,0,.04)}
.meta{display:flex;gap:12px;flex-wrap:wrap;color:#666;font-size:14px;margin-top:8px}
.status{display:inline-flex;padding:4px 10px;border-radius:999px;background:#f3f1ea;color:#6a5f4b;font-size:12px}
.empty,.err{background:#fff;border:1px dashed #d8d0c4;border-radius:18px;padding:24px;color:#666}
</style>
</head>
<body>
<main class="wrap">
  <div class="top">
    <div>
      <h1>购买记录</h1>
      <p class="sub">查看 <strong>%[1]s</strong> 已购买的单篇内容。</p>
    </div>
    <a href="/_cms/account">返回账户</a>
  </div>
  <div class="list" id="list"><div class="empty">正在加载购买记录…</div></div>
</main>
<script>
var SITE_SLUG = %[2]q;
var COOKIE_DOMAIN = %[3]q;
function tokenFromCookie(){var m=document.cookie.match(/(?:^|;\s*)access_token=([^;]*)/);return m?decodeURIComponent(m[1]):"";}
function getToken(){return localStorage.getItem("access_token")||tokenFromCookie()||"";}
function authHeaders(){var token=getToken();return token?{"Authorization":"Bearer "+token}:{ }; }
function ensureLogin(){if(!getToken()){window.location.href="/_cms/login?return_to=/_cms/account/purchases";return false;}return true;}
function fmtDate(v){if(!v)return "—";var d=new Date(v);if(isNaN(d.getTime()))return v;return d.toLocaleString();}
function esc(v){return String(v==null?"":v).replace(/[&<>"]/g,function(s){return({"&":"&amp;","<":"&lt;",">":"&gt;","\"":"&quot;"})[s];});}
function loadData(){
  if(!ensureLogin())return;
  fetch("/api/v1/site/"+encodeURIComponent(SITE_SLUG)+"/purchases",{headers:authHeaders()})
  .then(function(r){return r.json();})
  .then(function(d){
    if(!d||d.code!==0){throw new Error((d&&d.message)||"加载购买记录失败");}
    var items=d.data||[];
    var el=document.getElementById("list");
    if(!items.length){
      el.innerHTML='<div class="empty">你还没有购买记录。付费内容解锁后会显示在这里。</div>';
      return;
    }
    el.innerHTML=items.map(function(item){
      return '<section class="card">'+
        '<div class="status">'+esc(item.status||"completed")+'</div>'+
        '<h2 style="margin:12px 0 0;font-size:22px">'+esc(item.title||item.content_slug||("内容 #"+item.content_id))+'</h2>'+
        '<div class="meta">'+
          '<span>金额：'+esc(item.amount)+' '+esc(item.currency||"CNY")+'</span>'+
          '<span>购买时间：'+esc(fmtDate(item.purchased_at))+'</span>'+
        '</div>'+
        '<div class="actions" style="margin-top:16px"><a class="btn secondary" href="/_cms/purchase?purchase_id='+esc(item.id)+'&content_id='+esc(item.content_id)+'">查看状态</a></div>'+
      '</section>';
    }).join("");
  })
  .catch(function(err){
    document.getElementById("list").innerHTML='<div class="err">'+esc(err.message||"加载购买记录失败")+'</div>';
  });
}
loadData();
</script>
</body>
</html>`
