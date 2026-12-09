package build

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestBuildAllMenus_AutoMain(t *testing.T) {
	out, prov, err := BuildAllMenus("", MenuBuildOptions{
		SiteLangs:   []string{"zh", "en"},
		DefaultLang: "zh",
		LangPrefix: func(l string) string {
			if l == "zh" {
				return ""
			}
			return "/" + l
		},
		HasCategories: true,
		Categories: []CategoryMenuEntry{
			{Name: "技术", Slug: "tech", ContentCount: 10},
			{Name: "生活", Slug: "life", ContentCount: 5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// home + 2 category links = 3 items
	if len(out["zh"]["main"]) != 3 {
		t.Fatalf("zh main expected 3 items, got %d", len(out["zh"]["main"]))
	}
	if len(out["en"]["main"]) != 3 {
		t.Fatalf("en main expected 3 items, got %d", len(out["en"]["main"]))
	}
	if got := out["en"]["main"][0].URL; got != "/en/" {
		t.Errorf("en home url = %q, want /en/", got)
	}
	if got := out["zh"]["main"][0].URL; got != "/" {
		t.Errorf("zh home url = %q, want /", got)
	}
	// Category links should use category slug
	if got := out["zh"]["main"][1].URL; got != "/tech/" {
		t.Errorf("zh cat1 url = %q, want /tech/", got)
	}
	if got := out["zh"]["main"][2].URL; got != "/life/" {
		t.Errorf("zh cat2 url = %q, want /life/", got)
	}
	if prov["zh"]["main"] != menuSourceAuto {
		t.Errorf("zh main source = %v, want auto", prov["zh"]["main"])
	}
}

func TestBuildAllMenus_AutoMainOverflow(t *testing.T) {
	// When more than 5 categories (default max), a "more" link is appended.
	cats := make([]CategoryMenuEntry, 7)
	for i := range cats {
		cats[i] = CategoryMenuEntry{Name: "Cat" + string(rune('A'+i)), Slug: "cat-" + string(rune('a'+i)), ContentCount: 100 - i}
	}
	out, _, err := BuildAllMenus("", MenuBuildOptions{
		SiteLangs:     []string{"zh"},
		DefaultLang:   "zh",
		HasCategories: true,
		Categories:    cats,
	})
	if err != nil {
		t.Fatal(err)
	}
	items := out["zh"]["main"]
	// home + 5 categories + "more" = 7
	if len(items) != 7 {
		t.Fatalf("expected 7 items (home+5+more), got %d", len(items))
	}
	last := items[len(items)-1]
	if last.URL != "/posts/" {
		t.Errorf("overflow 'more' url = %q, want /posts/", last.URL)
	}
	if last.Name != "更多" {
		t.Errorf("overflow 'more' name = %q, want 更多", last.Name)
	}
}

func TestBuildAllMenus_NoCategories(t *testing.T) {
	out, _, _ := BuildAllMenus("", MenuBuildOptions{
		SiteLangs:     []string{"zh"},
		DefaultLang:   "zh",
		HasCategories: false,
	})
	if len(out["zh"]["main"]) != 2 {
		t.Fatalf("expected 2 items (no categories), got %d", len(out["zh"]["main"]))
	}
}

func TestBuildAllMenus_ExplicitConfig(t *testing.T) {
	settings := mustJSON(map[string]interface{}{
		"navigation": map[string]interface{}{
			"main": map[string]interface{}{
				"zh": []map[string]interface{}{
					{"name": "首页", "url": "/"},
					{"name": "关于", "url": "/about/"},
				},
			},
		},
	})
	out, prov, err := BuildAllMenus(settings, MenuBuildOptions{
		SiteLangs: []string{"zh"}, DefaultLang: "zh",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out["zh"]["main"]) != 2 {
		t.Fatalf("expected creator-set 2 items, got %d", len(out["zh"]["main"]))
	}
	if out["zh"]["main"][1].URL != "/about/" {
		t.Errorf("expected /about/, got %v", out["zh"]["main"][1].URL)
	}
	if prov["zh"]["main"] != menuSourceCreator {
		t.Errorf("source should be creator, got %v", prov["zh"]["main"])
	}
}

func TestBuildAllMenus_FallbackFromDefaultLang(t *testing.T) {
	// zh is configured, en is missing → en should fall back to zh items.
	settings := mustJSON(map[string]interface{}{
		"navigation": map[string]interface{}{
			"main": map[string]interface{}{
				"zh": []map[string]interface{}{
					{"name": "首页", "url": "/", "params": map[string]interface{}{"i18n_key": "home"}},
				},
			},
		},
	})
	out, prov, _ := BuildAllMenus(settings, MenuBuildOptions{
		SiteLangs: []string{"zh", "en"}, DefaultLang: "zh",
	})
	if len(out["en"]["main"]) != 1 {
		t.Fatalf("en should fallback to zh, got %d items", len(out["en"]["main"]))
	}
	if prov["en"]["main"] != menuSourceCreator {
		t.Errorf("source = %v, want creator (fallback from zh)", prov["en"]["main"])
	}
}

func TestBuildAllMenus_ExplicitEmptyArray(t *testing.T) {
	// main.zh = [] means "creator wants no menu in zh" → respect.
	settings := mustJSON(map[string]interface{}{
		"navigation": map[string]interface{}{
			"main": map[string]interface{}{
				"zh": []interface{}{},
			},
		},
	})
	out, _, _ := BuildAllMenus(settings, MenuBuildOptions{
		SiteLangs: []string{"zh"}, DefaultLang: "zh",
	})
	// Empty slice IS in the output, but Hugo will see no menu items.
	got := out["zh"]["main"]
	if got == nil {
		t.Fatalf("expected empty slice to be emitted (creator intent), got nil")
	}
	if len(got) != 0 {
		t.Fatalf("expected 0 items, got %d", len(got))
	}
}

func TestBuildAllMenus_LegacyArrayFormat(t *testing.T) {
	// settings.navigation = [items] (legacy) — should auto-upgrade to
	// {main: {<defaultLang>: [items]}}.
	settings := mustJSON(map[string]interface{}{
		"navigation": []map[string]interface{}{
			{"name": "首页", "url": "/"},
			{"name": "博客", "url": "/posts/"},
		},
	})
	out, _, err := BuildAllMenus(settings, MenuBuildOptions{
		SiteLangs: []string{"zh"}, DefaultLang: "zh",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out["zh"]["main"]) != 2 {
		t.Fatalf("expected legacy 2 items mapped to zh, got %d", len(out["zh"]["main"]))
	}
}

func TestBuildAllMenus_FooterMenuOptional(t *testing.T) {
	// Footer is configured; main missing → main auto, footer respected.
	settings := mustJSON(map[string]interface{}{
		"navigation": map[string]interface{}{
			"footer": map[string]interface{}{
				"zh": []map[string]interface{}{
					{"name": "联系", "url": "/contact/"},
				},
			},
		},
	})
	out, _, _ := BuildAllMenus(settings, MenuBuildOptions{
		SiteLangs: []string{"zh"}, DefaultLang: "zh", HasCategories: true,
		Categories: []CategoryMenuEntry{{Name: "技术", Slug: "tech", ContentCount: 3}},
	})
	if len(out["zh"]["main"]) == 0 {
		t.Fatal("main should be auto-constructed even when footer is configured")
	}
	if len(out["zh"]["footer"]) != 1 {
		t.Fatalf("footer expected 1 item, got %d", len(out["zh"]["footer"]))
	}
}

func TestBuildAllMenus_MalformedJSONFallsBackToAuto(t *testing.T) {
	// Garbage JSON shouldn't break the build — should silently auto-build.
	out, prov, err := BuildAllMenus(`{"navigation": "<<not valid>>"`, MenuBuildOptions{
		SiteLangs: []string{"zh"}, DefaultLang: "zh", HasCategories: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out["zh"]["main"]) != 2 {
		t.Fatalf("expected auto-build despite malformed json, got %d items", len(out["zh"]["main"]))
	}
	if prov["zh"]["main"] != menuSourceAuto {
		t.Errorf("provenance should be auto, got %v", prov["zh"]["main"])
	}
}

func TestBuildAllMenus_InjectsSystemMenuItemsIntoAutoMain(t *testing.T) {
	out, _, err := BuildAllMenus("", MenuBuildOptions{
		SiteLangs:   []string{"zh", "en"},
		DefaultLang: "zh",
		LangPrefix: func(l string) string {
			if l == "zh" {
				return ""
			}
			return "/" + l
		},
		HasCategories:         false,
		InjectSystemMenuItems: true,
		LoginURL:              "/_cms/login",
		RegisterURL:           "/_cms/register",
		AccountURL:            "/_cms/account",
	})
	if err != nil {
		t.Fatal(err)
	}

	zh := out["zh"]["main"]
	if len(zh) != 6 {
		t.Fatalf("zh main expected 6 items, got %d", len(zh))
	}
	if zh[2].URL != "/_cms/login" || zh[3].URL != "/_cms/register" || zh[4].URL != "/_cms/account" {
		t.Fatalf("system auth items missing or out of order: %#v", zh)
	}
	if zh[5].URL != "/en/" || zh[5].Name != "English" {
		t.Fatalf("expected zh menu to inject English switch, got %#v", zh[5])
	}

	en := out["en"]["main"]
	if len(en) != 6 {
		t.Fatalf("en main expected 6 items, got %d", len(en))
	}
	if en[5].URL != "/" || en[5].Name != "中文" {
		t.Fatalf("expected en menu to inject zh switch, got %#v", en[5])
	}
}

func TestBuildAllMenus_InjectsSystemMenuItemsIntoCreatorMainWithoutDupes(t *testing.T) {
	settings := mustJSON(map[string]interface{}{
		"navigation": map[string]interface{}{
			"main": map[string]interface{}{
				"zh": []map[string]interface{}{
					{"name": "首页", "url": "/"},
					{"name": "登录", "url": "/_cms/login"},
				},
			},
		},
	})
	out, _, err := BuildAllMenus(settings, MenuBuildOptions{
		SiteLangs:             []string{"zh"},
		DefaultLang:           "zh",
		InjectSystemMenuItems: true,
		LoginURL:              "/_cms/login",
		RegisterURL:           "/_cms/register",
		AccountURL:            "/_cms/account",
	})
	if err != nil {
		t.Fatal(err)
	}

	got := out["zh"]["main"]
	if len(got) != 4 {
		t.Fatalf("expected 4 items with login deduped, got %d", len(got))
	}
	wantURLs := []string{"/", "/_cms/login", "/_cms/register", "/_cms/account"}
	for i, want := range wantURLs {
		if got[i].URL != want {
			t.Fatalf("item %d url = %q, want %q", i, got[i].URL, want)
		}
	}
}

func TestMenuLabel_BuiltinFallback(t *testing.T) {
	cases := []struct {
		lang, key, want string
	}{
		{"zh", "home", "首页"},
		{"en", "home", "Home"},
		{"ja", "categories", "カテゴリ"},
		{"unknown_lang", "home", "Home"}, // unknown lang → en
		{"zh", "unknown_key", "unknown_key"},
	}
	for _, c := range cases {
		got := menuLabel(c.lang, c.key, nil)
		if got != c.want {
			t.Errorf("menuLabel(%s,%s) = %q, want %q", c.lang, c.key, got, c.want)
		}
	}
}

func TestMenuLabel_DictionaryWins(t *testing.T) {
	dict := map[string]map[string]string{
		"zh": {"home": "主页"},
	}
	if got := menuLabel("zh", "home", dict); got != "主页" {
		t.Errorf("dict should win over builtin, got %q", got)
	}
}

// helpers ─────────────────────────────────────────────────────────────────────

func mustJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// guard: ensure MenuItem JSON shape matches what we feed back through
// settings.navigation parsing.
func TestMenuItem_RoundTrip(t *testing.T) {
	in := MenuItem{
		Name: "首页", URL: "/", Weight: 10,
		Params: map[string]interface{}{"i18n_key": "home"},
	}
	b, _ := json.Marshal(in)
	var out MenuItem
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	// json round-tripping numeric → float64; normalise for comparison.
	if got, want := out.Params["i18n_key"], "home"; !reflect.DeepEqual(got, want) {
		t.Errorf("i18n_key got %v, want %v", got, want)
	}
}
