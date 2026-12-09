package build

import (
	"strings"
	"testing"
)

// helper: build a layout set from a list of paths
func layoutSet(paths ...string) map[string]bool {
	m := map[string]bool{}
	for _, p := range paths {
		m[p] = true
	}
	return m
}

func TestClassifyURLKind(t *testing.T) {
	cases := []struct {
		url, prefix string
		want        urlKind
	}{
		{"/", "", urlKindHome},
		{"/en/", "/en", urlKindHome},
		{"/posts/", "", urlKindSection},
		{"/en/posts/", "/en", urlKindSection},
		{"/categories/", "", urlKindTaxonomy},
		{"/categories/tech/", "", urlKindTerm},
		{"/tags/go/", "", urlKindTerm},
		{"/about/", "", urlKindSection},
		{"/posts/hello/", "", urlKindSingle},
		{"/posts/hello-world/", "", urlKindSingle},
		{"/x?a=b", "", urlKindSection},
	}
	for _, c := range cases {
		if got := classifyURLKind(c.url, c.prefix); got != c.want {
			t.Errorf("classify(%q, %q) = %v, want %v", c.url, c.prefix, got, c.want)
		}
	}
}

func TestIsExternalURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"/", false},
		{"/posts/", false},
		{"https://x.com", true},
		{"http://x.com", true},
		{"//x.com", true},
		{"mailto:a@b", true},
		{"tel:+1234", true},
	}
	for _, c := range cases {
		if got := isExternalURL(c.url); got != c.want {
			t.Errorf("isExternal(%q) = %v, want %v", c.url, got, c.want)
		}
	}
}

func TestCanRenderKind(t *testing.T) {
	withFallback := layoutSet("_default/list.html", "_default/single.html",
		"_default/baseof.html", "index.html")
	if !canRenderKind(withFallback, urlKindHome) {
		t.Error("home should be renderable with index.html present")
	}
	if !canRenderKind(withFallback, urlKindTerm) {
		t.Error("term should fall back to _default/list.html")
	}
	if canRenderKind(map[string]bool{}, urlKindHome) {
		t.Error("empty layout set must not satisfy any kind")
	}
}

func TestTemplateOriginResolverHomeHonorsExplicitLayoutBeforeRuntimeFallback(t *testing.T) {
	resolver := templateOriginResolver{
		activeLayouts:  layoutSet("home.html"),
		runtimeLayouts: layoutSet("index.html"),
	}
	hit := resolver.inspectHome("home")
	if hit.Origin != "active_theme" {
		t.Fatalf("Origin = %q, want active_theme", hit.Origin)
	}
	if hit.HitPath != "home.html" {
		t.Fatalf("HitPath = %q, want home.html", hit.HitPath)
	}
}

func TestTemplateOriginResolverHomeFallsBackOnlyWhenThemeHomeMissing(t *testing.T) {
	resolver := templateOriginResolver{
		runtimeLayouts: layoutSet("index.html"),
	}
	hit := resolver.inspectHome("home")
	if hit.Origin != "cms_runtime" {
		t.Fatalf("Origin = %q, want cms_runtime", hit.Origin)
	}
	if hit.HitPath != "index.html" {
		t.Fatalf("HitPath = %q, want index.html", hit.HitPath)
	}
}

func TestValidateMenuTriad_AllReachable(t *testing.T) {
	menus := map[string]map[string][]MenuItem{
		"zh": {"main": {
			{Name: "首页", URL: "/"},
			{Name: "博客", URL: "/posts/"},
			{Name: "分类", URL: "/categories/"},
			{Name: "外链", URL: "https://x.com"},
		}},
	}
	prov := map[string]map[string]menuSource{
		"zh": {"main": menuSourceCreator},
	}
	layouts := layoutSet("index.html", "_default/list.html", "_default/single.html")
	diags := ValidateMenuTriad(TriadCheckOptions{
		Menus: menus, Provenance: prov, Layouts: layouts,
	})
	if len(diags) != 0 {
		t.Fatalf("expected no diagnostics, got: %+v", diags)
	}
}

func TestValidateMenuTriad_AutoVsCreatorSeverity(t *testing.T) {
	// Identical broken menu, different provenance — auto = error, creator = warning.
	menus := map[string]map[string][]MenuItem{
		"zh": {"main": {{Name: "X", URL: "/posts/"}}},
	}
	layouts := layoutSet("index.html") // no list.html → /posts/ unreachable

	for _, src := range []menuSource{menuSourceAuto, menuSourceCreator} {
		prov := map[string]map[string]menuSource{"zh": {"main": src}}
		diags := ValidateMenuTriad(TriadCheckOptions{
			Menus: menus, Provenance: prov, Layouts: layouts,
		})
		if len(diags) != 1 {
			t.Fatalf("src=%v: want 1 diag, got %d", src, len(diags))
		}
		wantSeverity := "warning"
		if src == menuSourceAuto {
			wantSeverity = "error"
		}
		if diags[0].Severity != wantSeverity {
			t.Errorf("src=%v: severity = %q, want %q", src, diags[0].Severity, wantSeverity)
		}
		if diags[0].Code != "menu_unreachable" {
			t.Errorf("expected code menu_unreachable, got %q", diags[0].Code)
		}
		if !strings.Contains(diags[0].Message, "/posts/") {
			t.Errorf("message should reference URL: %s", diags[0].Message)
		}
	}
}

func TestValidateMenuTriad_LangPrefixStripped(t *testing.T) {
	// /en/posts/ should classify as section once /en/ prefix is stripped.
	menus := map[string]map[string][]MenuItem{
		"en": {"main": {{Name: "Posts", URL: "/en/posts/"}}},
	}
	prov := map[string]map[string]menuSource{"en": {"main": menuSourceAuto}}

	// With list.html available, en/posts/ should be reachable (no diag).
	layouts := layoutSet("_default/list.html")
	diags := ValidateMenuTriad(TriadCheckOptions{
		Menus: menus, Provenance: prov, Layouts: layouts,
		LangPrefixes: map[string]string{"en": "/en"},
	})
	if len(diags) != 0 {
		t.Errorf("with prefix stripping, /en/posts/ should be reachable: %+v", diags)
	}

	// Without list.html, it should fail.
	diags = ValidateMenuTriad(TriadCheckOptions{
		Menus: menus, Provenance: prov, Layouts: layoutSet("index.html"),
		LangPrefixes: map[string]string{"en": "/en"},
	})
	if len(diags) != 1 {
		t.Fatalf("expected 1 diag with no list layout, got %d", len(diags))
	}
}

func TestMergeLayoutSets(t *testing.T) {
	a := layoutSet("a.html", "b.html")
	b := layoutSet("b.html", "c.html")
	merged := MergeLayoutSets(a, b)
	if !merged["a.html"] || !merged["b.html"] || !merged["c.html"] {
		t.Errorf("merge should contain a, b, c: %v", merged)
	}
	if len(merged) != 3 {
		t.Errorf("merge size = %d, want 3", len(merged))
	}
}
