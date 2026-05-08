package router

// auth_pages.go — inline login/register HTML pages served on tenant domains.
//
// The platform frontend (Next.js) handles auth for the platform domain.
// For every other tenant domain (subdomain or custom domain), the router
// serves these lightweight pages so visitors can authenticate without
// being redirected away from the creator's site.
//
// Flow:
//   1. Visitor hits a blurred page → JS / CTA sends them to /login?return_to=URL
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
    还没有账号？<a href="/register?return_to=%[2]s">立即注册</a>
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
    已有账号？<a href="/login?return_to=%[2]s">立即登录</a>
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
    if (!d || d.code !== 0) { window.location.href = '/login?return_to=' + encodeURIComponent(RETURN_TO); return; }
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
  <div class="plans" id="plans"></div>
  <div class="empty" id="empty" style="display:none">暂无可用的订阅方案</div>

  <div class="login-hint">
    还没有账号？<a href="/register?return_to=/subscribe">注册</a> · 已有账号？<a href="/login?return_to=/subscribe">登录</a>
  </div>
</div>

<script>
var SITE_SLUG = %[2]q;
var COOKIE_DOMAIN = %[3]q;
var CYCLE_LABELS = {monthly:'月',quarterly:'季',yearly:'年',lifetime:'终身',free:'免费'};

function getToken() {
  var m = document.cookie.match(/(?:^|;\s*)access_token=([^;]*)/);
  return m ? decodeURIComponent(m[1]) : localStorage.getItem('access_token');
}

function showErr(msg) {
  var el = document.getElementById('err');
  el.textContent = msg; el.style.display = 'block';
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
    window.location.href = '/login?return_to=/subscribe';
    return;
  }
  btn.disabled = true; btn.textContent = '处理中…';
  document.getElementById('err').style.display = 'none';

  fetch('/api/v1/site/' + encodeURIComponent(SITE_SLUG) + '/subscribe', {
    method: 'POST',
    headers: {'Content-Type': 'application/json', 'Authorization': 'Bearer ' + token},
    body: JSON.stringify({plan_id: planId})
  })
  .then(function(r){ return r.json(); })
  .then(function(d){
    if (d.code !== 0) {
      showErr(d.message || '订阅失败');
      btn.disabled = false; btn.textContent = '重试';
      return;
    }
    btn.textContent = '已订阅 ✓';
    btn.style.background = '#16a34a';
    setTimeout(function(){ window.location.href = '/'; }, 1500);
  })
  .catch(function(){ showErr('网络错误，请重试'); btn.disabled=false; btn.textContent='重试'; });
}

function escHtml(s) {
  var d = document.createElement('div');
  d.textContent = s;
  return d.innerHTML;
}

loadPlans();
</script>
</body>
</html>`
