package build

// menu.go — Multi-language menu construction (Layer 1, §4.3 of the
// theme-fallback architecture).
//
// Source of truth is tenants.settings.navigation. Format upgraded in
// migration 026:
//
//   {
//     "main":   { "<lang>": [{name, url, weight, params}, …] },
//     "footer": { "<lang>": […] }
//   }
//
// Three-state semantics applied independently at every level:
//
//   - missing field             → auto-construct (only for "main")
//   - explicit empty array []   → respect (creator wants no menu in this lang)
//   - explicit non-empty array  → use as-is
//
// Per-language fallback chain when a language entry is missing:
//
//   1. main.<default_lang>           → use it (i18n_key on items helps render)
//   2. main.<first available lang>   → use it
//   3. autoConstructMenu(<lang>)     → only for the "main" menu
//
// Output goes into the Hugo config's `languages.<lang>.menus.<name>` block.

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// MenuItem is a single navigation entry. Mirrors what we expose to Hugo
// front matter `[[menu.main]]` style — minus Hugo-specific bits like
// pageRef which we never need.
type MenuItem struct {
	Name   string                 `json:"name" yaml:"name"`
	URL    string                 `json:"url" yaml:"url"`
	Weight int                    `json:"weight,omitempty" yaml:"weight,omitempty"`
	Params map[string]interface{} `json:"params,omitempty" yaml:"params,omitempty"`
	// External marks the item as opening in a new tab; consumed by themes
	// that opt-in to it, ignored otherwise.
	External bool `json:"external,omitempty" yaml:"external,omitempty"`
}

// MenuConfig is the full navigation structure: menuName → lang → items.
type MenuConfig map[string]map[string][]MenuItem

// menuSource records where a per-(lang,menu) entry came from. Used by the
// triad consistency check in §5.4 — auto-generated menus failing reachability
// is a build error, creator-set menus only emit warnings.
type menuSource string

const (
	menuSourceCreator menuSource = "creator"
	menuSourceAuto    menuSource = "auto"
)

// MenuBuildOptions controls auto-construction defaults.
type MenuBuildOptions struct {
	// SiteLangs is the full list of languages declared by the site.
	// Must include DefaultLang.
	SiteLangs []string
	// DefaultLang is the primary language used for cross-language fallback.
	DefaultLang string
	// LangPrefix maps a language code to the URL prefix it uses
	// (e.g. zh→"" if zh is default-no-prefix, en→"/en"). When nil, no
	// prefix is added.
	LangPrefix func(lang string) string
	// HasCategories is true when at least one site-level category exists.
	// Drives whether the auto-built menu includes a "categories" entry.
	HasCategories bool
	// Categories holds category metadata with content counts, ordered by
	// content count descending. Only categories with ShowInMenu=true are
	// included. Used to build per-category menu items when no creator
	// menu is configured.
	Categories []CategoryMenuEntry
	// MaxCategoryMenuItems caps how many per-category links appear in the
	// auto-built menu. When there are more menu-visible categories, a
	// "more" link pointing to /posts/ (the full article list) is appended.
	// 0 means use the default (5).
	MaxCategoryMenuItems int
	// I18n is the merged i18n dictionary used to label auto-built menu
	// items. Maps lang → key → text. When the lookup misses we fall back
	// to a built-in default label table (§4.3.4).
	I18n map[string]map[string]string
	// InjectSystemMenuItems appends platform-managed entries such as login,
	// register, account, and language switches to the main menu. Themes
	// render these like any other menu item, so no extra system CSS is
	// required.
	InjectSystemMenuItems bool
	// LoginURL / RegisterURL / AccountURL are the platform entrypoints
	// exposed through the injected system menu items.
	LoginURL    string
	RegisterURL string
	AccountURL  string
}

// CategoryMenuEntry is the minimal category info needed for auto-menu
// construction. Populated from the build pipeline's CategoryMeta.
type CategoryMenuEntry struct {
	Name         string
	Slug         string
	ContentCount int
}

// resolvedMenu is one fully resolved (menu_name, lang) menu with provenance.
type resolvedMenu struct {
	Items  []MenuItem
	Source menuSource
}

// BuildAllMenus parses the raw Settings JSON, applies three-state semantics
// per language, and returns:
//
//	per-lang map[lang]map[menuName][]MenuItem  — for Hugo config emission
//	provenance map[lang]map[menuName]menuSource — for the triad checker
//
// rawSettings is the full tenants.settings JSON string (may be empty).
func BuildAllMenus(rawSettings string, opts MenuBuildOptions) (
	out map[string]map[string][]MenuItem,
	prov map[string]map[string]menuSource,
	err error,
) {
	if len(opts.SiteLangs) == 0 {
		return nil, nil, fmt.Errorf("BuildAllMenus: SiteLangs is required")
	}
	if opts.DefaultLang == "" {
		opts.DefaultLang = opts.SiteLangs[0]
	}
	if opts.LangPrefix == nil {
		opts.LangPrefix = func(string) string { return "" }
	}

	cfg, parseErr := parseNavigationFromSettings(rawSettings, opts.DefaultLang)
	// Parse failures degrade silently to "no creator config"; the upgraded
	// format is recent so legacy or invalid JSON should not break a build.
	if parseErr != nil {
		cfg = nil
	}

	// Determine which menus to emit. "main" is always considered (auto if
	// not configured). Every menu the creator has explicitly configured
	// (e.g. "footer") is emitted.
	menus := map[string]bool{"main": true}
	for name := range cfg {
		menus[name] = true
	}
	menuNames := make([]string, 0, len(menus))
	for n := range menus {
		menuNames = append(menuNames, n)
	}
	sort.Strings(menuNames)

	out = make(map[string]map[string][]MenuItem, len(opts.SiteLangs))
	prov = make(map[string]map[string]menuSource, len(opts.SiteLangs))
	for _, lang := range opts.SiteLangs {
		out[lang] = map[string][]MenuItem{}
		prov[lang] = map[string]menuSource{}
	}

	for _, menuName := range menuNames {
		perLang, hasMenu := cfg[menuName]

		for _, lang := range opts.SiteLangs {
			items, source := resolveMenuForLang(menuName, lang, perLang, hasMenu, opts)
			if items != nil {
				out[lang][menuName] = withInjectedSystemMenuItems(menuName, lang, items, opts)
				prov[lang][menuName] = source
			}
		}
	}

	return out, prov, nil
}

// resolveMenuForLang implements the three-state + fallback chain described
// in §4.3.2 / §4.3.3.
func resolveMenuForLang(
	menuName, lang string,
	perLang map[string][]MenuItem, hasMenu bool,
	opts MenuBuildOptions,
) ([]MenuItem, menuSource) {

	if hasMenu {
		// Stage 1: explicit per-lang config.
		if items, ok := perLang[lang]; ok {
			// items may be nil (entry exists but value was null) or empty
			// array (explicit-empty intent); both mean "respect creator,
			// no auto". Only the empty-array case actually emits — nil
			// means "missing"; treat as fallback chain.
			if items == nil {
				// fall through to fallback chain below
			} else {
				return items, menuSourceCreator
			}
		}

		// Stage 2: fallback to default language.
		if items, ok := perLang[opts.DefaultLang]; ok && items != nil {
			return items, menuSourceCreator
		}

		// Stage 3: fallback to first available language.
		fallbackLangs := make([]string, 0, len(perLang))
		for k := range perLang {
			fallbackLangs = append(fallbackLangs, k)
		}
		sort.Strings(fallbackLangs)
		for _, l := range fallbackLangs {
			if items := perLang[l]; items != nil {
				return items, menuSourceCreator
			}
		}
	}

	// Stage 4: auto-construct (only for "main"; other menus don't auto).
	if menuName == "main" {
		return autoConstructMainMenu(lang, opts), menuSourceAuto
	}
	return nil, ""
}

// autoConstructMainMenu builds the default main menu for a given language.
// Items use i18n_key for label translation; the "Name" field is a sensible
// default (label looked up from i18n table or a built-in fallback).
//
// When categories are available (opts.Categories), individual category links
// are added to the menu ordered by content count (most articles first).
// If there are more menu-visible categories than MaxCategoryMenuItems (default
// 5), only the top N are shown and a trailing "more" link pointing to /posts/
// is appended so visitors can browse the full article list.
func autoConstructMainMenu(lang string, opts MenuBuildOptions) []MenuItem {
	prefix := opts.LangPrefix(lang)
	items := []MenuItem{
		{
			Name:   menuLabel(lang, "home", opts.I18n),
			URL:    prefix + "/",
			Weight: 10,
			Params: map[string]interface{}{"i18n_key": "home"},
		},
	}

	maxItems := opts.MaxCategoryMenuItems
	if maxItems <= 0 {
		maxItems = 5
	}

	// When we have per-category metadata, emit individual category links
	// instead of a single "posts" entry. This gives visitors direct access
	// to the sections they care about.
	if len(opts.Categories) > 0 {
		overflow := len(opts.Categories) > maxItems
		shown := opts.Categories
		if overflow {
			shown = opts.Categories[:maxItems]
		}

		for i, cat := range shown {
			items = append(items, MenuItem{
				Name:   cat.Name,
				URL:    prefix + "/" + cat.Slug + "/",
				Weight: 20 + i,
			})
		}

		if overflow {
			// "More" / "更多" link pointing to full article list
			items = append(items, MenuItem{
				Name:   menuLabel(lang, "more", opts.I18n),
				URL:    prefix + "/posts/",
				Weight: 20 + maxItems,
				Params: map[string]interface{}{"i18n_key": "more"},
			})
		}
	} else {
		// No category data — fall back to a generic "posts" link.
		items = append(items, MenuItem{
			Name:   menuLabel(lang, "posts", opts.I18n),
			URL:    prefix + "/posts/",
			Weight: 20,
			Params: map[string]interface{}{"i18n_key": "posts"},
		})
	}

	return items
}

func withInjectedSystemMenuItems(menuName, lang string, items []MenuItem, opts MenuBuildOptions) []MenuItem {
	if menuName != "main" || !opts.InjectSystemMenuItems {
		return items
	}
	return appendSystemMenuItems(lang, items, opts)
}

func appendSystemMenuItems(lang string, items []MenuItem, opts MenuBuildOptions) []MenuItem {
	out := append([]MenuItem(nil), items...)

	addIfMissing := func(item MenuItem) {
		if strings.TrimSpace(item.URL) == "" {
			return
		}
		for _, existing := range out {
			if sameMenuURL(existing.URL, item.URL) {
				return
			}
		}
		out = append(out, item)
	}

	addIfMissing(MenuItem{
		Name:   menuLabel(lang, "login", opts.I18n),
		URL:    opts.LoginURL,
		Weight: 900,
		Params: map[string]interface{}{"system_menu": true, "system_menu_key": "login"},
	})
	addIfMissing(MenuItem{
		Name:   menuLabel(lang, "register", opts.I18n),
		URL:    opts.RegisterURL,
		Weight: 910,
		Params: map[string]interface{}{"system_menu": true, "system_menu_key": "register"},
	})
	addIfMissing(MenuItem{
		Name:   menuLabel(lang, "account", opts.I18n),
		URL:    opts.AccountURL,
		Weight: 920,
		Params: map[string]interface{}{"system_menu": true, "system_menu_key": "account"},
	})

	if len(opts.SiteLangs) > 1 {
		weight := 980
		for _, targetLang := range opts.SiteLangs {
			if strings.EqualFold(strings.TrimSpace(targetLang), strings.TrimSpace(lang)) {
				continue
			}
			addIfMissing(MenuItem{
				Name:   languageDisplayName(targetLang),
				URL:    joinMenuURLPrefix(opts.LangPrefix(targetLang)),
				Weight: weight,
				Params: map[string]interface{}{"system_menu": true, "system_menu_key": "language", "language": targetLang},
			})
			weight++
		}
	}

	return out
}

func joinMenuURLPrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	switch prefix {
	case "", "/":
		return "/"
	default:
		if !strings.HasPrefix(prefix, "/") {
			prefix = "/" + prefix
		}
		return strings.TrimRight(prefix, "/") + "/"
	}
}

func sameMenuURL(a, b string) bool {
	return normalizeMenuURL(a) == normalizeMenuURL(b)
}

func normalizeMenuURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if raw == "/" {
		return "/"
	}
	if strings.HasSuffix(raw, "/") {
		raw = strings.TrimRight(raw, "/")
	}
	return raw
}

// menuLabel resolves the localised label for a key, falling back through:
//
//  1. opts.I18n[lang][key]
//  2. builtin default for (key, lang)
//  3. the key itself (last resort)
func menuLabel(lang, key string, dict map[string]map[string]string) string {
	if dict != nil {
		if perLang, ok := dict[lang]; ok {
			if s, ok := perLang[key]; ok && s != "" {
				return s
			}
		}
	}
	if defaults, ok := builtinMenuLabels[lang]; ok {
		if s, ok := defaults[key]; ok {
			return s
		}
	}
	if defaults, ok := builtinMenuLabels["en"]; ok {
		if s, ok := defaults[key]; ok {
			return s
		}
	}
	return key
}

// builtinMenuLabels is the last-resort label dictionary, used when neither
// the merged i18n dictionary nor the theme has a translation. Kept tight
// (only auto-menu keys) — full i18n bundle lives in pkg/build/fallback/i18n.
var builtinMenuLabels = map[string]map[string]string{
	"zh": {"home": "首页", "posts": "文章", "categories": "分类", "tags": "标签", "about": "关于", "more": "更多", "login": "登录", "register": "注册", "account": "账户"},
	"en": {"home": "Home", "posts": "Posts", "categories": "Categories", "tags": "Tags", "about": "About", "more": "More", "login": "Login", "register": "Register", "account": "Account"},
	"ja": {"home": "ホーム", "posts": "投稿", "categories": "カテゴリ", "tags": "タグ", "about": "概要", "more": "もっと", "login": "ログイン", "register": "登録", "account": "アカウント"},
	"ko": {"home": "홈", "posts": "게시물", "categories": "카테고리", "tags": "태그", "about": "소개", "more": "더보기", "login": "로그인", "register": "가입", "account": "계정"},
	"es": {"home": "Inicio", "posts": "Publicaciones", "categories": "Categorías", "tags": "Etiquetas", "about": "Acerca de", "more": "Más", "login": "Iniciar sesión", "register": "Registrarse", "account": "Cuenta"},
	"fr": {"home": "Accueil", "posts": "Articles", "categories": "Catégories", "tags": "Étiquettes", "about": "À propos", "more": "Plus", "login": "Connexion", "register": "Inscription", "account": "Compte"},
	"de": {"home": "Startseite", "posts": "Beiträge", "categories": "Kategorien", "tags": "Schlagwörter", "about": "Über", "more": "Mehr", "login": "Anmelden", "register": "Registrieren", "account": "Konto"},
	"ru": {"home": "Главная", "posts": "Статьи", "categories": "Категории", "tags": "Теги", "about": "О проекте", "more": "Ещё", "login": "Войти", "register": "Регистрация", "account": "Аккаунт"},
}

// ─────────────────────────────────────────────────────────────────────────────
// Settings parsing
// ─────────────────────────────────────────────────────────────────────────────

// parseNavigationFromSettings extracts settings.navigation, upgrading the
// legacy single-array format ([items]) to the new map format on the fly.
//
// The DB migration 026 already runs this upgrade once at the SQL level for
// existing data, but in-memory legacy detection is a useful safety net for
// any payloads still carrying the old shape.
func parseNavigationFromSettings(rawSettings, primaryLang string) (MenuConfig, error) {
	if strings.TrimSpace(rawSettings) == "" {
		return nil, nil
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rawSettings), &settings); err != nil {
		return nil, fmt.Errorf("parse settings: %w", err)
	}
	navRaw, ok := settings["navigation"]
	if !ok || len(navRaw) == 0 {
		return nil, nil
	}

	// Detect legacy array format: first non-whitespace byte is '['.
	if first := firstNonWS(navRaw); first == '[' {
		var legacy []MenuItem
		if err := json.Unmarshal(navRaw, &legacy); err != nil {
			return nil, fmt.Errorf("parse legacy navigation: %w", err)
		}
		if primaryLang == "" {
			primaryLang = "zh"
		}
		return MenuConfig{
			"main": {primaryLang: legacy},
		}, nil
	}

	// New format: {menuName: {lang: [items]}}.
	var cfg MenuConfig
	if err := json.Unmarshal(navRaw, &cfg); err != nil {
		return nil, fmt.Errorf("parse navigation: %w", err)
	}
	return cfg, nil
}

func firstNonWS(b []byte) byte {
	for _, c := range b {
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			continue
		}
		return c
	}
	return 0
}
