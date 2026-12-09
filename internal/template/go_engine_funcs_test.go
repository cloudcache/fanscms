package template

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Bug fix tests
// ---------------------------------------------------------------------------

func TestFuncTitleCase(t *testing.T) {
	cases := []struct{ in, want string }{
		{"hello world", "Hello World"},
		{"the quick brown fox", "The Quick Brown Fox"},
		{"already Title", "Already Title"},
		{"ALLCAPS", "ALLCAPS"},         // only first letter matters
		{"go is great", "Go Is Great"},
		{"", ""},
	}
	for _, c := range cases {
		got := funcTitleCase(c.in)
		if got != c.want {
			t.Errorf("funcTitleCase(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// Verify the old wrong behavior no longer occurs: "hello" must NOT become "HELLO"
	if funcTitleCase("hello") == "HELLO" {
		t.Error("title must not return all-uppercase")
	}
}

func TestFuncTrim(t *testing.T) {
	cases := []struct {
		s, cutset, want string
	}{
		{"  hello  ", " ", "hello"},
		{"--hello--", "-", "hello"},
		{"xxhelloxx", "x", "hello"},
		{"hello", "xyz", "hello"},
		{"", " ", ""},
	}
	for _, c := range cases {
		got := funcTrim(c.s, c.cutset)
		if got != c.want {
			t.Errorf("funcTrim(%q, %q) = %q, want %q", c.s, c.cutset, got, c.want)
		}
	}
}

func TestFuncWhereV2_ImplicitEq(t *testing.T) {
	type Post struct{ Type string }
	posts := []Post{{"article"}, {"page"}, {"article"}}
	got, err := funcWhereV2(posts, "Type", "article")
	if err != nil {
		t.Fatal(err)
	}
	result := got.([]Post)
	if len(result) != 2 {
		t.Errorf("expected 2 articles, got %d", len(result))
	}
}

func TestFuncWhereV2_Operators(t *testing.T) {
	type Item struct{ Score int }
	items := []Item{{1}, {3}, {5}, {7}}

	// ">"
	got, err := funcWhereV2(items, "Score", ">", 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.([]Item)) != 2 {
		t.Errorf("Score > 4: want 2 items, got %d", len(got.([]Item)))
	}

	// "!="
	got, err = funcWhereV2(items, "Score", "!=", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.([]Item)) != 3 {
		t.Errorf("Score != 3: want 3 items, got %d", len(got.([]Item)))
	}

	// "<="
	got, err = funcWhereV2(items, "Score", "<=", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.([]Item)) != 2 {
		t.Errorf("Score <= 3: want 2 items, got %d", len(got.([]Item)))
	}
}

func TestFuncWhereV2_In(t *testing.T) {
	type Post2 struct{ Tag string }
	posts2 := []Post2{{"go"}, {"python"}, {"go"}}
	got, err := funcWhereV2(posts2, "Tag", "in", []string{"go", "rust"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.([]Post2)) != 2 {
		t.Errorf("Tag in [go,rust]: want 2, got %d", len(got.([]Post2)))
	}
}

func TestFuncWhereV2_BadOperator(t *testing.T) {
	items := []int{1, 2, 3}
	_, err := funcWhereV2(items, "X", "???", 1)
	if err == nil {
		t.Error("expected error for unknown operator")
	}
}

// ---------------------------------------------------------------------------
// String function tests
// ---------------------------------------------------------------------------

func TestFuncTrimPrefix(t *testing.T) {
	if got := funcTrimPrefix("/", "/hello"); got != "hello" {
		t.Errorf("got %q", got)
	}
	if got := funcTrimPrefix("x", "hello"); got != "hello" {
		t.Errorf("got %q", got)
	}
}

func TestFuncTrimSuffix(t *testing.T) {
	if got := funcTrimSuffix("/", "hello/"); got != "hello" {
		t.Errorf("got %q", got)
	}
}

func TestFuncChomp(t *testing.T) {
	cases := []struct{ in, want string }{
		{"hello\n", "hello"},
		{"hello\r\n", "hello"},
		{"hello\n\n", "hello"},
		{"hello", "hello"},
	}
	for _, c := range cases {
		if got := funcChomp(c.in); got != c.want {
			t.Errorf("chomp(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFuncSubstr(t *testing.T) {
	cases := []struct {
		s    string
		start, length int
		hasLength bool
		want string
	}{
		{"hello", 0, 3, true, "hel"},
		{"hello", 1, 0, false, "ello"},
		{"hello", -2, 0, false, "lo"},
		{"日本語", 1, 2, true, "本語"},
	}
	for _, c := range cases {
		var got string
		if c.hasLength {
			got = funcSubstr(c.s, c.start, c.length)
		} else {
			got = funcSubstr(c.s, c.start)
		}
		if got != c.want {
			t.Errorf("substr(%q, %d, ...) = %q, want %q", c.s, c.start, got, c.want)
		}
	}
}

func TestFuncAnchorize(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Hello World", "hello-world"},
		{"Go 1.21 Released!", "go-1-21-released"},
		{"  spaces  ", "spaces"},
		{"a--b", "a-b"},
	}
	for _, c := range cases {
		got := funcAnchorize(c.in)
		if got != c.want {
			t.Errorf("anchorize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFuncFindRE(t *testing.T) {
	matches, err := funcFindRE(`\d+`, "abc 123 def 456")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 2 || matches[0] != "123" || matches[1] != "456" {
		t.Errorf("unexpected matches: %v", matches)
	}

	// With n limit
	matches, err = funcFindRE(`\d+`, "abc 123 def 456", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0] != "123" {
		t.Errorf("unexpected limited matches: %v", matches)
	}
}

// ---------------------------------------------------------------------------
// Collection function tests
// ---------------------------------------------------------------------------

func TestFuncIn(t *testing.T) {
	// Slice check
	if !funcIn([]string{"go", "rust", "python"}, "go") {
		t.Error("expected go in slice")
	}
	if funcIn([]string{"go", "rust"}, "java") {
		t.Error("expected java NOT in slice")
	}
	// String substring check
	if !funcIn("Hello World", "World") {
		t.Error("expected 'World' in 'Hello World'")
	}
}

func TestFuncAppend(t *testing.T) {
	s := []string{"a", "b"}
	got, err := funcAppend(s, "c")
	if err != nil {
		t.Fatal(err)
	}
	result := got.([]string)
	if len(result) != 3 || result[2] != "c" {
		t.Errorf("unexpected append result: %v", result)
	}
}

func TestFuncUniq(t *testing.T) {
	s := []string{"a", "b", "a", "c", "b"}
	got, err := funcUniq(s)
	if err != nil {
		t.Fatal(err)
	}
	result := got.([]string)
	if len(result) != 3 {
		t.Errorf("expected 3 unique items, got %d: %v", len(result), result)
	}
}

func TestFuncUnion(t *testing.T) {
	a := []string{"a", "b"}
	b := []string{"b", "c"}
	got, err := funcUnion(a, b)
	if err != nil {
		t.Fatal(err)
	}
	result := got.([]string)
	if len(result) != 3 {
		t.Errorf("union: expected 3, got %d: %v", len(result), result)
	}
}

func TestFuncIntersect(t *testing.T) {
	a := []string{"a", "b", "c"}
	b := []string{"b", "c", "d"}
	got, err := funcIntersect(a, b)
	if err != nil {
		t.Fatal(err)
	}
	result := got.([]string)
	if len(result) != 2 {
		t.Errorf("intersect: expected 2, got %d: %v", len(result), result)
	}
}

func TestFuncComplement(t *testing.T) {
	main := []string{"a", "b", "c", "d"}
	excl := []string{"b", "d"}
	got, err := funcComplement(main, excl)
	if err != nil {
		t.Fatal(err)
	}
	result := got.([]string)
	if len(result) != 2 || result[0] != "a" || result[1] != "c" {
		t.Errorf("complement: got %v", result)
	}
}

func TestFuncShuffle(t *testing.T) {
	s := []int{1, 2, 3, 4, 5}
	got, err := funcShuffle(s)
	if err != nil {
		t.Fatal(err)
	}
	result := got.([]int)
	if len(result) != 5 {
		t.Errorf("shuffle: expected 5 elements, got %d", len(result))
	}
	// Verify all original elements are present
	sum := 0
	for _, v := range result {
		sum += v
	}
	if sum != 15 {
		t.Errorf("shuffle: sum should be 15 (all original elements), got %d", sum)
	}
}

func TestFuncMerge(t *testing.T) {
	base := map[string]interface{}{"a": 1, "b": 2}
	over := map[string]interface{}{"b": 99, "c": 3}
	got := funcMerge(base, over)
	if got["a"] != 1 || got["b"] != 99 || got["c"] != 3 {
		t.Errorf("merge: unexpected result %v", got)
	}
	// Original maps not mutated
	if base["b"] != 2 {
		t.Error("merge must not mutate base map")
	}
}

func TestFuncGroup(t *testing.T) {
	type Post struct{ Type string }
	posts := []Post{{"article"}, {"page"}, {"article"}, {"page"}, {"note"}}
	got, err := funcGroup(posts, "Type")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Errorf("expected 3 groups, got %d", len(got))
	}
	// First group should be "article" (insertion order)
	if got[0].Key != "article" {
		t.Errorf("first group key = %v, want 'article'", got[0].Key)
	}
	articles := got[0].Values.([]Post)
	if len(articles) != 2 {
		t.Errorf("expected 2 articles, got %d", len(articles))
	}
}

// ---------------------------------------------------------------------------
// Math function tests
// ---------------------------------------------------------------------------

func TestMathFunctions(t *testing.T) {
	cases := []struct {
		name string
		fn   func() (float64, error)
		want float64
	}{
		{"abs(-3)", func() (float64, error) { return funcMathAbs(-3.0) }, 3},
		{"ceil(2.1)", func() (float64, error) { return funcMathCeil(2.1) }, 3},
		{"floor(2.9)", func() (float64, error) { return funcMathFloor(2.9) }, 2},
		{"round(2.5)", func() (float64, error) { return funcMathRound(2.5) }, 3},
		{"sqrt(9)", func() (float64, error) { return funcMathSqrt(9.0) }, 3},
		{"pow(2,10)", func() (float64, error) { return funcMathPow(2, 10) }, 1024},
		{"max(3,7)", func() (float64, error) { return funcMathMax(3, 7) }, 7},
		{"min(3,7)", func() (float64, error) { return funcMathMin(3, 7) }, 3},
	}
	for _, c := range cases {
		got, err := c.fn()
		if err != nil {
			t.Errorf("%s: error %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
	}
}

// ---------------------------------------------------------------------------
// Type conversion tests
// ---------------------------------------------------------------------------

func TestFuncConvInt(t *testing.T) {
	cases := []struct {
		in   interface{}
		want int
	}{
		{42, 42},
		{3.7, 3},
		{"42", 42},
		{"3.14", 3},
		{"unparseable", 0},
		{true, 1},
		{false, 0},
	}
	for _, c := range cases {
		got, err := funcConvInt(c.in)
		if err != nil && c.want != 0 {
			t.Errorf("int(%v): unexpected error %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("int(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestFuncConvFloat(t *testing.T) {
	got, err := funcConvFloat("3.14")
	if err != nil || got != 3.14 {
		t.Errorf("float('3.14') = %v, %v", got, err)
	}
}

func TestFuncConvBool(t *testing.T) {
	cases := []struct {
		in   interface{}
		want bool
	}{
		{true, true},
		{false, false},
		{"", false},
		{"0", false},
		{"false", false},
		{"hello", true},
		{1, true},
		{0, false},
	}
	for _, c := range cases {
		if got := funcConvBool(c.in); got != c.want {
			t.Errorf("bool(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

// ---------------------------------------------------------------------------
// Date function tests
// ---------------------------------------------------------------------------

func TestFuncTimeConvert(t *testing.T) {
	// Single-arg: RFC3339
	ts, err := funcTimeConvert("2026-04-26T10:00:00Z")
	if err != nil {
		t.Fatalf("time('2026-04-26T10:00:00Z'): %v", err)
	}
	if ts.Year() != 2026 || ts.Month() != 4 || ts.Day() != 26 {
		t.Errorf("wrong date: %v", ts)
	}

	// Single-arg: date-only
	ts, err = funcTimeConvert("2026-04-26")
	if err != nil {
		t.Fatalf("time('2026-04-26'): %v", err)
	}
	if ts.Year() != 2026 {
		t.Errorf("wrong year: %v", ts)
	}

	// Two-arg: custom layout
	ts, err = funcTimeConvert("02 Jan 2006", "26 Apr 2026")
	if err != nil {
		t.Fatalf("time(layout, val): %v", err)
	}
	if ts.Year() != 2026 {
		t.Errorf("wrong year: %v", ts)
	}
}

func TestFuncDuration(t *testing.T) {
	d, err := funcDuration("s", 30)
	if err != nil {
		t.Fatal(err)
	}
	if d != 30*time.Second {
		t.Errorf("duration: got %v, want 30s", d)
	}
	d, err = funcDuration("m", 5)
	if err != nil {
		t.Fatal(err)
	}
	if d != 5*time.Minute {
		t.Errorf("duration: got %v, want 5m", d)
	}
}

// ---------------------------------------------------------------------------
// Encoding function tests
// ---------------------------------------------------------------------------

func TestFuncBase64(t *testing.T) {
	enc := funcBase64Encode("hello world")
	dec, err := funcBase64Decode(enc)
	if err != nil {
		t.Fatal(err)
	}
	if dec != "hello world" {
		t.Errorf("base64 roundtrip failed: %q", dec)
	}
}

func TestFuncJsonify(t *testing.T) {
	got, err := funcJsonify(map[string]interface{}{"key": "value"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `"key"`) || !strings.Contains(got, `"value"`) {
		t.Errorf("jsonify: unexpected output %q", got)
	}
}

func TestFuncMD5(t *testing.T) {
	// Gravatar uses MD5 of lowercased email.
	got := funcMD5("test@example.com")
	if len(got) != 32 {
		t.Errorf("md5 should return 32 hex chars, got %d: %q", len(got), got)
	}
}

func TestFuncSHA256(t *testing.T) {
	got := funcSHA256Hex("hello")
	if len(got) != 64 {
		t.Errorf("sha256 should return 64 hex chars, got %d: %q", len(got), got)
	}
}

// ---------------------------------------------------------------------------
// HTML / safety function tests
// ---------------------------------------------------------------------------

func TestFuncHTMLEscapeUnescape(t *testing.T) {
	raw := `<script>alert("xss")</script>`
	escaped := funcHTMLEscape(raw)
	if strings.Contains(escaped, "<script>") {
		t.Errorf("htmlEscape did not escape: %q", escaped)
	}
	roundtrip := funcHTMLUnescape(escaped)
	if roundtrip != raw {
		t.Errorf("htmlUnescape roundtrip failed: %q", roundtrip)
	}
}

// ---------------------------------------------------------------------------
// Highlight function tests
// ---------------------------------------------------------------------------

func TestFuncHighlight(t *testing.T) {
	// Valid language
	html, err := funcHighlight(`fmt.Println("hello")`, "go")
	if err != nil {
		t.Fatal(err)
	}
	if string(html) == "" {
		t.Error("highlight returned empty output")
	}

	// Unknown language — should fall back gracefully
	html, err = funcHighlight(`some code`, "unknownlang123")
	if err != nil {
		t.Fatal(err)
	}
	if string(html) == "" {
		t.Error("highlight fallback returned empty output")
	}
}

// ---------------------------------------------------------------------------
// fieldValueByPath tests
// ---------------------------------------------------------------------------

func TestFieldValueByPath(t *testing.T) {
	type Inner struct{ Value string }
	type Outer struct {
		Name   string
		Params Inner
	}
	o := Outer{Name: "test", Params: Inner{Value: "nested"}}
	v := fieldValueByPath(reflect.ValueOf(o), "Params.Value")
	if v != "nested" {
		t.Errorf("fieldValueByPath nested: got %v, want 'nested'", v)
	}
	v = fieldValueByPath(reflect.ValueOf(o), "Name")
	if v != "test" {
		t.Errorf("fieldValueByPath top-level: got %v, want 'test'", v)
	}
}

func TestFieldValueByPath_ViaWhere(t *testing.T) {
	type Params struct{ Series string }
	type Post struct {
		Title  string
		Params Params
	}
	posts := []Post{
		{"A", Params{"go-basics"}},
		{"B", Params{"rust-tour"}},
		{"C", Params{"go-basics"}},
	}
	got, err := funcWhereV2(posts, "Params.Series", "go-basics")
	if err != nil {
		t.Fatal(err)
	}
	result := got.([]Post)
	if len(result) != 2 {
		t.Errorf("nested path filter: expected 2, got %d", len(result))
	}
}

// ---------------------------------------------------------------------------
// Template integration: verify new functions work in Go html/template
// ---------------------------------------------------------------------------

func TestNewFuncsInTemplate(t *testing.T) {
	eng := NewGoEngine()

	cases := []struct {
		name   string
		tmpl   string
		want   string
	}{
		{
			"title",
			`{{ title "hello world" }}`,
			"Hello World",
		},
		{
			"trim with cutset",
			`{{ trim "--hello--" "-" }}`,
			"hello",
		},
		{
			"trimPrefix",
			`{{ trimPrefix "/" "/foo/bar" }}`,
			"foo/bar",
		},
		{
			"in slice",
			`{{ if in .Tags "go" }}yes{{ else }}no{{ end }}`,
			"yes",
		},
		{
			"in string",
			`{{ if in "Hello World" "World" }}yes{{ else }}no{{ end }}`,
			"yes",
		},
		{
			"math abs",
			`{{ abs -5 }}`,
			"5",
		},
		{
			"ceil",
			`{{ ceil 2.1 }}`,
			"3",
		},
		{
			// safeHTML needed because jsonify returns a plain string;
			// without it Go template auto-escapes the quotes.
			"jsonify",
			`{{ safeHTML (jsonify .Val) }}`,
			`"hello"`,
		},
		{
			"base64",
			`{{ base64Encode "hi" }}`,
			"aGk=",
		},
		{
			"anchorize",
			`{{ anchorize "Hello World!" }}`,
			"hello-world",
		},
		{
			"int conversion",
			`{{ int "42" }}`,
			"42",
		},
		{
			// htmlEscape returns a plain string; using safeHTML wraps it so
			// Go template doesn't double-escape.
			"htmlEscape via safeHTML",
			`{{ safeHTML (htmlEscape "<b>bold</b>") }}`,
			"&lt;b&gt;bold&lt;/b&gt;",
		},
		{
			"chomp",
			`{{ chomp "hello\n" }}`,
			"hello",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := eng.RenderString(c.tmpl, map[string]interface{}{
				"Tags": []string{"go", "rust"},
				"Val":  "hello",
			})
			if err != nil {
				t.Fatalf("RenderString(%q): %v", c.tmpl, err)
			}
			if strings.TrimSpace(got) != c.want {
				t.Errorf("got %q, want %q", strings.TrimSpace(got), c.want)
			}
		})
	}
}

func TestWhereOperatorsInTemplate(t *testing.T) {
	type Post struct {
		Title string
		Score int
	}
	data := map[string]interface{}{
		"Posts": []Post{
			{"A", 1},
			{"B", 5},
			{"C", 10},
		},
	}
	eng := NewGoEngine()

	// Implicit ==
	got, err := eng.RenderString(`{{ len (where .Posts "Score" 5) }}`, data)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(got) != "1" {
		t.Errorf("where ==: got %q, want '1'", got)
	}

	// Explicit >
	got, err = eng.RenderString(`{{ len (where .Posts "Score" ">" 4) }}`, data)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(got) != "2" {
		t.Errorf("where >4: got %q, want '2'", got)
	}

	// !=
	got, err = eng.RenderString(`{{ len (where .Posts "Score" "!=" 5) }}`, data)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(got) != "2" {
		t.Errorf("where !=5: got %q, want '2'", got)
	}
}

func TestPartialCachedInTemplate(t *testing.T) {
	// Build a minimal theme directory with one partial.
	dir := t.TempDir()
	partialsDir := filepath.Join(dir, "layouts", "partials")
	if err := os.MkdirAll(partialsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(partialsDir, "card.html"),
		[]byte(`<div>{{ .Title }}</div>`),
		0644,
	); err != nil {
		t.Fatal(err)
	}

	eng := NewGoEngine()
	if err := eng.LoadTheme(dir); err != nil {
		t.Fatal(err)
	}

	ns := &partialsFuncs{engine: eng}

	result1, err := ns.IncludeCached("card", map[string]interface{}{"Title": "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	if string(result1) != "<div>Hello</div>" {
		t.Errorf("partials.IncludeCached: got %q", result1)
	}

	// Second call with same args → cache hit, same result.
	result2, err := ns.IncludeCached("card", map[string]interface{}{"Title": "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	if result1 != result2 {
		t.Errorf("cached result differs from first render")
	}

	// Different context → different result (not a cache hit).
	result3, err := ns.IncludeCached("card", map[string]interface{}{"Title": "World"})
	if err != nil {
		t.Fatal(err)
	}
	if string(result3) != "<div>World</div>" {
		t.Errorf("different ctx: got %q", result3)
	}
}
