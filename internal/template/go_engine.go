package template

import (
	"bytes"
	"fmt"
	gotemplate "html/template"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// GoEngine is a Hugo-compatible Go html/template engine.
type GoEngine struct {
	mu         sync.RWMutex
	templates  *gotemplate.Template
	funcMap    gotemplate.FuncMap
	themePath  string
	shortcodes map[string]*gotemplate.Template
	sandboxed  bool // true = tenant mode, dangerous functions removed
}

// NewGoEngine creates a new GoEngine with built-in template functions.
func NewGoEngine() *GoEngine {
	e := &GoEngine{
		funcMap:    make(gotemplate.FuncMap),
		shortcodes: make(map[string]*gotemplate.Template),
	}
	e.registerBuiltinFuncs()
	return e
}

// NewSandboxedGoEngine creates a GoEngine suitable for tenant templates.
// It removes dangerous functions (safeHTML, safeCSS, safeJS) that can bypass
// Go's auto-escaping, preventing XSS via tenant-uploaded templates.
func NewSandboxedGoEngine() *GoEngine {
	e := &GoEngine{
		funcMap:    make(gotemplate.FuncMap),
		shortcodes: make(map[string]*gotemplate.Template),
		sandboxed:  true,
	}
	e.registerBuiltinFuncs()

	// Remove dangerous escape-bypass functions
	delete(e.funcMap, "safeHTML")
	delete(e.funcMap, "safeCSS")
	delete(e.funcMap, "safeJS")

	// Replace with no-op versions that always escape
	e.funcMap["safeHTML"] = func(s interface{}) string {
		return fmt.Sprint(s) // returns plain string → auto-escaped by html/template
	}
	e.funcMap["safeCSS"] = func(s interface{}) string {
		return fmt.Sprint(s)
	}
	e.funcMap["safeJS"] = func(s interface{}) string {
		return fmt.Sprint(s)
	}

	return e
}

// registerBuiltinFuncs adds Hugo-compatible template functions.
func (e *GoEngine) registerBuiltinFuncs() {
	e.funcMap["markdownify"] = funcMarkdownify
	e.funcMap["safeHTML"] = funcSafeHTML
	e.funcMap["safeCSS"] = funcSafeCSS
	e.funcMap["safeJS"] = funcSafeJS
	e.funcMap["dateFormat"] = funcDateFormat
	e.funcMap["now"] = funcNow
	e.funcMap["truncate"] = funcTruncate
	e.funcMap["plainify"] = funcPlainify
	e.funcMap["humanize"] = funcHumanize
	e.funcMap["lower"] = strings.ToLower
	e.funcMap["upper"] = strings.ToUpper
	e.funcMap["title"] = strings.ToTitle
	e.funcMap["replace"] = funcReplace
	e.funcMap["replaceRE"] = funcReplaceRE
	e.funcMap["trim"] = strings.TrimSpace
	e.funcMap["split"] = strings.Split
	e.funcMap["delimit"] = funcDelimit
	e.funcMap["dict"] = funcDict
	e.funcMap["slice"] = funcSlice
	e.funcMap["first"] = funcFirst
	e.funcMap["last"] = funcLast
	e.funcMap["after"] = funcAfter
	e.funcMap["sort"] = funcSort
	e.funcMap["where"] = funcWhere
	e.funcMap["default"] = funcDefault
	e.funcMap["isset"] = funcIsset
	e.funcMap["hasPrefix"] = strings.HasPrefix
	e.funcMap["hasSuffix"] = strings.HasSuffix
	e.funcMap["len"] = funcLen
	e.funcMap["add"] = funcAdd
	e.funcMap["sub"] = funcSub
	e.funcMap["mul"] = funcMul
	e.funcMap["div"] = funcDiv
	e.funcMap["mod"] = funcMod
	e.funcMap["seq"] = funcSeq
	e.funcMap["urlize"] = funcUrlize
	e.funcMap["relURL"] = funcRelURL
	e.funcMap["absURL"] = funcAbsURL
	e.funcMap["paidContent"] = funcPaidContent
	e.funcMap["tierCheck"] = funcTierCheck
	e.funcMap["readTime"] = funcReadTime

	// partial is registered as a closure that captures the engine
	e.funcMap["partial"] = func(name string, ctx interface{}) (gotemplate.HTML, error) {
		return e.renderPartial(name, ctx)
	}
}

// ---------------------------------------------------------------------------
// Engine interface implementation
// ---------------------------------------------------------------------------

// LoadTheme loads all templates from a theme directory.
// It expects a Hugo-style layout:
//
//	themePath/
//	  layouts/
//	    _default/
//	      baseof.html
//	      single.html
//	      list.html
//	    partials/
//	      header.html
//	      footer.html
//	    shortcodes/
//	      youtube.html
func (e *GoEngine) LoadTheme(themePath string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.themePath = themePath

	// Create a root template with the func map.
	root := gotemplate.New("").Funcs(e.funcMap)

	layoutsDir := filepath.Join(themePath, "layouts")

	// First, check for baseof.html to use as the base template.
	baseofPath := filepath.Join(layoutsDir, "_default", "baseof.html")
	if data, err := os.ReadFile(baseofPath); err == nil {
		if _, err := root.New("baseof.html").Parse(string(data)); err != nil {
			return fmt.Errorf("parsing baseof.html: %w", err)
		}
	}

	// Walk all .html files in layouts.
	err := filepath.WalkDir(layoutsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".html" {
			return nil
		}

		relPath, _ := filepath.Rel(layoutsDir, path)
		relPath = filepath.ToSlash(relPath)

		// Skip baseof.html — already loaded above.
		if relPath == "_default/baseof.html" {
			return nil
		}

		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return fmt.Errorf("reading %s: %w", relPath, readErr)
		}
		content := string(data)

		// Shortcodes go into a separate map.
		if strings.HasPrefix(relPath, "shortcodes/") {
			scName := strings.TrimPrefix(relPath, "shortcodes/")
			scName = strings.TrimSuffix(scName, ".html")
			t := gotemplate.New(scName).Funcs(e.funcMap)
			if _, err := t.Parse(content); err != nil {
				return fmt.Errorf("parsing shortcode %s: %w", scName, err)
			}
			e.shortcodes[scName] = t
			return nil
		}

		// Determine template name.
		tmplName := relPath
		if strings.HasPrefix(relPath, "partials/") {
			// Keep as partials/xxx.html
			tmplName = relPath
		}

		// If the template contains {{ define "main" }}, associate it with baseof.
		if strings.Contains(content, `{{ define "main" }}`) || strings.Contains(content, `{{define "main"}}`) || strings.Contains(content, `{{- define "main" -}}`) {
			// Clone baseof and add this template on top.
			if base := root.Lookup("baseof.html"); base != nil {
				cloned, cloneErr := base.Clone()
				if cloneErr != nil {
					return fmt.Errorf("cloning baseof for %s: %w", tmplName, cloneErr)
				}
				cloned = cloned.Funcs(e.funcMap)
				if _, err := cloned.Parse(content); err != nil {
					return fmt.Errorf("parsing %s with baseof: %w", tmplName, err)
				}
				// Add the composed template to root under the relPath name.
				if _, err := root.AddParseTree(tmplName, cloned.Tree); err != nil {
					// Fallback: just parse it normally.
					if _, err2 := root.New(tmplName).Parse(content); err2 != nil {
						return fmt.Errorf("parsing %s: %w", tmplName, err2)
					}
				}
				return nil
			}
		}

		// Normal template.
		if _, err := root.New(tmplName).Parse(content); err != nil {
			return fmt.Errorf("parsing %s: %w", tmplName, err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("walking theme layouts: %w", err)
	}

	e.templates = root
	return nil
}

// Render executes a named template with the given context.
func (e *GoEngine) Render(name string, ctx interface{}) (string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.templates == nil {
		return "", fmt.Errorf("no templates loaded; call LoadTheme first")
	}

	t := e.templates.Lookup(name)
	if t == nil {
		return "", fmt.Errorf("template %q not found", name)
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, ctx); err != nil {
		return "", fmt.Errorf("executing template %q: %w", name, err)
	}
	return buf.String(), nil
}

// RenderString parses and executes a one-off template string.
func (e *GoEngine) RenderString(tmplStr string, ctx interface{}) (string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	t := gotemplate.New("inline").Funcs(e.funcMap)
	if _, err := t.Parse(tmplStr); err != nil {
		return "", fmt.Errorf("parsing inline template: %w", err)
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, ctx); err != nil {
		return "", fmt.Errorf("executing inline template: %w", err)
	}
	return buf.String(), nil
}

// HasTemplate checks if a template with the given name exists.
func (e *GoEngine) HasTemplate(name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.templates == nil {
		return false
	}
	return e.templates.Lookup(name) != nil
}

// RegisterFunc registers a custom template function.
// Templates must be reloaded after calling this for the function to be available.
func (e *GoEngine) RegisterFunc(name string, fn interface{}) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.funcMap[name] = fn
}

// ---------------------------------------------------------------------------
// Shortcode processing
// ---------------------------------------------------------------------------

var (
	// Matches {{< name args />}} (self-closing)
	shortcodeSelfClosingRE = regexp.MustCompile(`\{\{<\s*(\w+)((?:\s+[^>])*?)\s*/>\}\}`)
	// Matches opening tag {{< name args >}} (non-self-closing)
	shortcodeOpenRE = regexp.MustCompile(`\{\{<\s*(\w+)((?:\s+[^>])*?)\s*>\}\}`)
	// Matches closing tag {{< /name >}}
	shortcodeCloseRE = regexp.MustCompile(`\{\{<\s*/(\w+)\s*>\}\}`)
)

// findPairedShortcodes finds all paired shortcode occurrences by matching
// opening and closing tags with the same name (Go regexp has no backreferences).
func findPairedShortcodes(content string) []struct {
	FullMatch string
	Name      string
	Args      string
	Inner     string
	Start     int
	End       int
} {
	var results []struct {
		FullMatch string
		Name      string
		Args      string
		Inner     string
		Start     int
		End       int
	}
	opens := shortcodeOpenRE.FindAllStringSubmatchIndex(content, -1)
	for _, openIdx := range opens {
		// Check this is not a self-closing tag
		selfClose := shortcodeSelfClosingRE.FindStringIndex(content[openIdx[0]:])
		if selfClose != nil && selfClose[0] == 0 {
			continue
		}
		name := content[openIdx[2]:openIdx[3]]
		args := ""
		if openIdx[4] >= 0 && openIdx[5] >= 0 {
			args = content[openIdx[4]:openIdx[5]]
		}
		// Find the corresponding closing tag
		closeRE := regexp.MustCompile(`\{\{<\s*/` + regexp.QuoteMeta(name) + `\s*>\}\}`)
		rest := content[openIdx[1]:]
		closeLoc := closeRE.FindStringIndex(rest)
		if closeLoc == nil {
			continue
		}
		inner := rest[:closeLoc[0]]
		end := openIdx[1] + closeLoc[1]
		results = append(results, struct {
			FullMatch string
			Name      string
			Args      string
			Inner     string
			Start     int
			End       int
		}{
			FullMatch: content[openIdx[0]:end],
			Name:      name,
			Args:      args,
			Inner:     inner,
			Start:     openIdx[0],
			End:       end,
		})
	}
	return results
}

// ShortcodeContext is the data available inside a shortcode template.
type ShortcodeContext struct {
	Params []string
	Inner  gotemplate.HTML
	Page   interface{}
}

// ProcessShortcodes expands Hugo-style shortcodes in content.
func (e *GoEngine) ProcessShortcodes(content string, ctx interface{}) (string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var lastErr error

	// Process paired shortcodes first (replace from end to preserve offsets).
	pairs := findPairedShortcodes(content)
	result := content
	for i := len(pairs) - 1; i >= 0; i-- {
		p := pairs[i]
		t, ok := e.shortcodes[p.Name]
		if !ok {
			continue
		}
		sc := ShortcodeContext{
			Params: parseShortcodeArgs(p.Args),
			Inner:  gotemplate.HTML(p.Inner),
			Page:   ctx,
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, sc); err != nil {
			lastErr = fmt.Errorf("executing shortcode %q: %w", p.Name, err)
			continue
		}
		result = result[:p.Start] + buf.String() + result[p.End:]
	}

	// Process self-closing shortcodes.
	result = shortcodeSelfClosingRE.ReplaceAllStringFunc(result, func(match string) string {
		parts := shortcodeSelfClosingRE.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		name := parts[1]
		args := parseShortcodeArgs(parts[2])

		t, ok := e.shortcodes[name]
		if !ok {
			return match
		}

		sc := ShortcodeContext{
			Params: args,
			Page:   ctx,
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, sc); err != nil {
			lastErr = fmt.Errorf("executing shortcode %q: %w", name, err)
			return match
		}
		return buf.String()
	})

	return result, lastErr
}

func parseShortcodeArgs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var args []string
	var current strings.Builder
	inQuote := false
	quoteChar := byte(0)
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if inQuote {
			if ch == quoteChar {
				inQuote = false
			} else {
				current.WriteByte(ch)
			}
		} else if ch == '"' || ch == '\'' {
			inQuote = true
			quoteChar = ch
		} else if ch == ' ' || ch == '\t' {
			if current.Len() > 0 {
				args = append(args, current.String())
				current.Reset()
			}
		} else {
			current.WriteByte(ch)
		}
	}
	if current.Len() > 0 {
		args = append(args, current.String())
	}
	return args
}

// renderPartial executes a partial template and returns HTML.
func (e *GoEngine) renderPartial(name string, ctx interface{}) (gotemplate.HTML, error) {
	if e.templates == nil {
		return "", fmt.Errorf("no templates loaded")
	}

	// Try partials/name.html, then partials/name.
	candidates := []string{
		"partials/" + name + ".html",
		"partials/" + name,
	}
	for _, candidate := range candidates {
		t := e.templates.Lookup(candidate)
		if t != nil {
			var buf bytes.Buffer
			if err := t.Execute(&buf, ctx); err != nil {
				return "", fmt.Errorf("executing partial %q: %w", name, err)
			}
			return gotemplate.HTML(buf.String()), nil
		}
	}
	return "", fmt.Errorf("partial %q not found", name)
}

// ---------------------------------------------------------------------------
// Built-in template functions
// ---------------------------------------------------------------------------

// markdownify returns the input as safe HTML.
// Actual Markdown-to-HTML conversion is done upstream by goldmark; this just
// marks already-converted HTML as safe, or passes raw strings through.
func funcMarkdownify(s string) gotemplate.HTML {
	return gotemplate.HTML(s)
}

func funcSafeHTML(s string) gotemplate.HTML {
	return gotemplate.HTML(s)
}

func funcSafeCSS(s string) gotemplate.CSS {
	return gotemplate.CSS(s)
}

func funcSafeJS(s string) gotemplate.JS {
	return gotemplate.JS(s)
}

// dateFormat formats a time.Time using Go's reference time layout.
func funcDateFormat(layout string, t time.Time) string {
	return t.Format(layout)
}

func funcNow() time.Time {
	return time.Now()
}

// truncate truncates a string to n characters, appending "..." if truncated.
func funcTruncate(n int, s string) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	if n <= 3 {
		return string(runes[:n])
	}
	return string(runes[:n-3]) + "..."
}

// plainify strips HTML tags from a string.
var htmlTagRE = regexp.MustCompile(`<[^>]*>`)

func funcPlainify(s string) string {
	return strings.TrimSpace(htmlTagRE.ReplaceAllString(s, ""))
}

// humanize converts a snake_case or camelCase string to a human-readable form.
func funcHumanize(s string) string {
	// Replace underscores and hyphens with spaces.
	s = strings.NewReplacer("_", " ", "-", " ").Replace(s)
	// Insert space before uppercase runs in camelCase.
	var result strings.Builder
	for i, r := range s {
		if i > 0 && unicode.IsUpper(r) {
			prev := rune(s[i-1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) {
				result.WriteRune(' ')
			}
		}
		result.WriteRune(r)
	}
	out := result.String()
	// Title-case the first character.
	if len(out) > 0 {
		runes := []rune(out)
		runes[0] = unicode.ToUpper(runes[0])
		out = string(runes)
	}
	return out
}

func funcReplace(s, old, new string) string {
	return strings.ReplaceAll(s, old, new)
}

func funcReplaceRE(pattern, replacement, s string) (string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return s, fmt.Errorf("replaceRE: invalid pattern %q: %w", pattern, err)
	}
	return re.ReplaceAllString(s, replacement), nil
}

// delimit joins a slice of strings with a delimiter.
// An optional last delimiter can be provided for the final join.
func funcDelimit(items interface{}, delimiter string, lastDelimiter ...string) (string, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return "", nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return fmt.Sprint(items), nil
	}
	n := v.Len()
	if n == 0 {
		return "", nil
	}
	strs := make([]string, n)
	for i := 0; i < n; i++ {
		strs[i] = fmt.Sprint(v.Index(i).Interface())
	}
	if len(lastDelimiter) > 0 && lastDelimiter[0] != "" && n > 1 {
		last := strs[n-1]
		strs = strs[:n-1]
		return strings.Join(strs, delimiter) + lastDelimiter[0] + last, nil
	}
	return strings.Join(strs, delimiter), nil
}

// dict creates a map from alternating key-value pairs.
func funcDict(args ...interface{}) (map[string]interface{}, error) {
	if len(args)%2 != 0 {
		return nil, fmt.Errorf("dict: odd number of arguments")
	}
	m := make(map[string]interface{}, len(args)/2)
	for i := 0; i < len(args); i += 2 {
		key, ok := args[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict: key at position %d is not a string", i)
		}
		m[key] = args[i+1]
	}
	return m, nil
}

// slice creates a slice from variadic arguments.
func funcSlice(args ...interface{}) []interface{} {
	return args
}

// first returns the first n items from a slice.
func funcFirst(n int, items interface{}) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("first: expected slice, got %T", items)
	}
	if n <= 0 {
		return reflect.MakeSlice(v.Type(), 0, 0).Interface(), nil
	}
	if n > v.Len() {
		n = v.Len()
	}
	return v.Slice(0, n).Interface(), nil
}

// last returns the last n items from a slice.
func funcLast(n int, items interface{}) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("last: expected slice, got %T", items)
	}
	if n <= 0 {
		return reflect.MakeSlice(v.Type(), 0, 0).Interface(), nil
	}
	length := v.Len()
	if n > length {
		n = length
	}
	return v.Slice(length-n, length).Interface(), nil
}

// after returns items after the first n elements.
func funcAfter(n int, items interface{}) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("after: expected slice, got %T", items)
	}
	length := v.Len()
	if n >= length {
		return reflect.MakeSlice(v.Type(), 0, 0).Interface(), nil
	}
	if n < 0 {
		n = 0
	}
	return v.Slice(n, length).Interface(), nil
}

// funcSort sorts a slice of structs/maps by a key in the given direction.
// Usage: sort collection "FieldName" "asc"|"desc"
func funcSort(items interface{}, args ...string) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("sort: expected slice, got %T", items)
	}
	length := v.Len()
	if length == 0 {
		return items, nil
	}

	key := ""
	direction := "asc"
	if len(args) > 0 {
		key = args[0]
	}
	if len(args) > 1 {
		direction = strings.ToLower(args[1])
	}

	// Make a copy so we don't mutate the original.
	sorted := make([]reflect.Value, length)
	for i := 0; i < length; i++ {
		sorted[i] = v.Index(i)
	}

	sort.SliceStable(sorted, func(i, j int) bool {
		a := fieldValue(sorted[i], key)
		b := fieldValue(sorted[j], key)
		cmp := compareValues(a, b)
		if direction == "desc" {
			return cmp > 0
		}
		return cmp < 0
	})

	result := reflect.MakeSlice(v.Type(), length, length)
	for i, val := range sorted {
		result.Index(i).Set(val)
	}
	return result.Interface(), nil
}

// funcWhere filters a slice where a field equals a given value.
// Usage: where collection "FieldName" value
func funcWhere(items interface{}, key string, value interface{}) (interface{}, error) {
	v := reflect.ValueOf(items)
	if !v.IsValid() {
		return nil, nil
	}
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, fmt.Errorf("where: expected slice, got %T", items)
	}

	result := reflect.MakeSlice(v.Type(), 0, v.Len())
	targetStr := fmt.Sprint(value)

	for i := 0; i < v.Len(); i++ {
		elem := v.Index(i)
		fv := fieldValue(elem, key)
		if fv == nil {
			continue
		}
		if fmt.Sprint(fv) == targetStr {
			result = reflect.Append(result, elem)
		}
	}
	return result.Interface(), nil
}

// funcDefault returns the second argument if the first is "empty".
func funcDefault(dflt, given interface{}) interface{} {
	if given == nil {
		return dflt
	}
	v := reflect.ValueOf(given)
	switch v.Kind() {
	case reflect.String:
		if v.String() == "" {
			return dflt
		}
	case reflect.Slice, reflect.Map, reflect.Array:
		if v.Len() == 0 {
			return dflt
		}
	case reflect.Bool:
		if !v.Bool() {
			return dflt
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v.Int() == 0 {
			return dflt
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if v.Uint() == 0 {
			return dflt
		}
	case reflect.Float32, reflect.Float64:
		if v.Float() == 0 {
			return dflt
		}
	case reflect.Ptr, reflect.Interface:
		if v.IsNil() {
			return dflt
		}
	}
	return given
}

// isset checks if a map key or struct field exists and is non-nil.
func funcIsset(item interface{}, key string) bool {
	if item == nil {
		return false
	}
	v := reflect.ValueOf(item)
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return false
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Map:
		mapVal := v.MapIndex(reflect.ValueOf(key))
		return mapVal.IsValid()
	case reflect.Struct:
		field := v.FieldByName(key)
		return field.IsValid()
	}
	return false
}

// funcLen returns the length of a string, slice, map, or array.
func funcLen(item interface{}) (int, error) {
	if item == nil {
		return 0, nil
	}
	v := reflect.ValueOf(item)
	switch v.Kind() {
	case reflect.String:
		return utf8.RuneCountInString(v.String()), nil
	case reflect.Slice, reflect.Map, reflect.Array:
		return v.Len(), nil
	}
	return 0, fmt.Errorf("len: unsupported type %T", item)
}

// Arithmetic functions

func funcAdd(a, b interface{}) (interface{}, error) {
	af, bf, err := toFloats(a, b)
	if err != nil {
		return nil, fmt.Errorf("add: %w", err)
	}
	result := af + bf
	if isIntLike(a) && isIntLike(b) {
		return int(result), nil
	}
	return result, nil
}

func funcSub(a, b interface{}) (interface{}, error) {
	af, bf, err := toFloats(a, b)
	if err != nil {
		return nil, fmt.Errorf("sub: %w", err)
	}
	result := af - bf
	if isIntLike(a) && isIntLike(b) {
		return int(result), nil
	}
	return result, nil
}

func funcMul(a, b interface{}) (interface{}, error) {
	af, bf, err := toFloats(a, b)
	if err != nil {
		return nil, fmt.Errorf("mul: %w", err)
	}
	result := af * bf
	if isIntLike(a) && isIntLike(b) {
		return int(result), nil
	}
	return result, nil
}

func funcDiv(a, b interface{}) (interface{}, error) {
	af, bf, err := toFloats(a, b)
	if err != nil {
		return nil, fmt.Errorf("div: %w", err)
	}
	if bf == 0 {
		return nil, fmt.Errorf("div: division by zero")
	}
	result := af / bf
	if isIntLike(a) && isIntLike(b) {
		return int(result), nil
	}
	return result, nil
}

func funcMod(a, b interface{}) (int, error) {
	ai, err := toInt(a)
	if err != nil {
		return 0, fmt.Errorf("mod: first arg: %w", err)
	}
	bi, err := toInt(b)
	if err != nil {
		return 0, fmt.Errorf("mod: second arg: %w", err)
	}
	if bi == 0 {
		return 0, fmt.Errorf("mod: division by zero")
	}
	return ai % bi, nil
}

// seq generates a sequence of integers.
// seq(n) => 1..n, seq(a, b) => a..b, seq(a, inc, b) => a, a+inc, ...
func funcSeq(args ...int) ([]int, error) {
	switch len(args) {
	case 1:
		n := args[0]
		if n <= 0 {
			return nil, nil
		}
		result := make([]int, n)
		for i := range result {
			result[i] = i + 1
		}
		return result, nil
	case 2:
		start, end := args[0], args[1]
		if start <= end {
			result := make([]int, 0, end-start+1)
			for i := start; i <= end; i++ {
				result = append(result, i)
			}
			return result, nil
		}
		result := make([]int, 0, start-end+1)
		for i := start; i >= end; i-- {
			result = append(result, i)
		}
		return result, nil
	case 3:
		start, inc, end := args[0], args[1], args[2]
		if inc == 0 {
			return nil, fmt.Errorf("seq: increment must not be zero")
		}
		var result []int
		if inc > 0 {
			for i := start; i <= end; i += inc {
				result = append(result, i)
			}
		} else {
			for i := start; i >= end; i += inc {
				result = append(result, i)
			}
		}
		return result, nil
	default:
		return nil, fmt.Errorf("seq: expected 1-3 arguments, got %d", len(args))
	}
}

// urlize converts a string to a URL-friendly slug.
func funcUrlize(s string) string {
	s = strings.ToLower(s)
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		if r == ' ' || r == '/' {
			return '-'
		}
		// Keep CJK characters.
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			return r
		}
		return -1
	}, s)
	// Collapse multiple hyphens.
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	s = strings.Trim(s, "-")
	return s
}

// relURL prepends a leading slash if not already present.
func funcRelURL(s string) string {
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	return "/" + s
}

// absURL converts a relative URL to absolute using the site BaseURL.
// Since we don't have access to site config directly in a function, this is a
// best-effort that ensures URLs start with "/".
func funcAbsURL(s string) string {
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	return s
}

// paidContent wraps content in a paid-content marker div.
func funcPaidContent(tier string, content gotemplate.HTML) gotemplate.HTML {
	return gotemplate.HTML(fmt.Sprintf(
		`<div class="paid-content" data-tier="%s">%s</div>`,
		gotemplate.HTMLEscapeString(tier), string(content),
	))
}

// tierCheck returns true if the user has access to the given tier.
// In templates this is used as: {{if tierCheck .RequiredTier .UserTier}}
func funcTierCheck(required, current string) bool {
	if required == "" {
		return true
	}
	tiers := map[string]int{
		"free":    0,
		"basic":   1,
		"premium": 2,
		"vip":     3,
	}
	reqLevel, ok := tiers[strings.ToLower(required)]
	if !ok {
		return false
	}
	curLevel, ok := tiers[strings.ToLower(current)]
	if !ok {
		return false
	}
	return curLevel >= reqLevel
}

// readTime estimates reading time for text content.
// Uses ~400 characters/minute for Chinese text, ~200 words/minute for English.
func funcReadTime(content string) int {
	// Strip HTML tags.
	plain := funcPlainify(content)
	if plain == "" {
		return 0
	}

	// Count CJK characters and non-CJK words separately.
	cjkCount := 0
	var wordBuf strings.Builder
	var words []string

	for _, r := range plain {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			cjkCount++
			if wordBuf.Len() > 0 {
				words = append(words, wordBuf.String())
				wordBuf.Reset()
			}
		} else if unicode.IsSpace(r) || unicode.IsPunct(r) {
			if wordBuf.Len() > 0 {
				words = append(words, wordBuf.String())
				wordBuf.Reset()
			}
		} else {
			wordBuf.WriteRune(r)
		}
	}
	if wordBuf.Len() > 0 {
		words = append(words, wordBuf.String())
	}

	// CJK: ~400 chars/min, Latin: ~200 words/min
	cjkMinutes := float64(cjkCount) / 400.0
	latinMinutes := float64(len(words)) / 200.0
	total := cjkMinutes + latinMinutes

	result := int(math.Ceil(total))
	if result < 1 && (cjkCount > 0 || len(words) > 0) {
		result = 1
	}
	return result
}

// ---------------------------------------------------------------------------
// Reflection helpers
// ---------------------------------------------------------------------------

// fieldValue extracts a field from a struct or map by name.
func fieldValue(v reflect.Value, key string) interface{} {
	if key == "" {
		return v.Interface()
	}
	// Dereference pointers/interfaces.
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Struct:
		f := v.FieldByName(key)
		if f.IsValid() {
			return f.Interface()
		}
	case reflect.Map:
		mapVal := v.MapIndex(reflect.ValueOf(key))
		if mapVal.IsValid() {
			return mapVal.Interface()
		}
	}
	return nil
}

// compareValues compares two interface{} values for sorting.
func compareValues(a, b interface{}) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}

	// Try string comparison.
	as, aIsStr := a.(string)
	bs, bIsStr := b.(string)
	if aIsStr && bIsStr {
		return strings.Compare(as, bs)
	}

	// Try numeric comparison.
	af, aOk := toFloat(a)
	bf, bOk := toFloat(b)
	if aOk && bOk {
		switch {
		case af < bf:
			return -1
		case af > bf:
			return 1
		default:
			return 0
		}
	}

	// Try time.Time comparison.
	at, aIsTime := a.(time.Time)
	bt, bIsTime := b.(time.Time)
	if aIsTime && bIsTime {
		switch {
		case at.Before(bt):
			return -1
		case at.After(bt):
			return 1
		default:
			return 0
		}
	}

	// Fallback: string representation.
	return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

func toFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float32:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func toFloats(a, b interface{}) (float64, float64, error) {
	af, ok := toFloat(a)
	if !ok {
		return 0, 0, fmt.Errorf("cannot convert %T to number", a)
	}
	bf, ok := toFloat(b)
	if !ok {
		return 0, 0, fmt.Errorf("cannot convert %T to number", b)
	}
	return af, bf, nil
}

func toInt(v interface{}) (int, error) {
	f, ok := toFloat(v)
	if !ok {
		return 0, fmt.Errorf("cannot convert %T to int", v)
	}
	return int(f), nil
}

func isIntLike(v interface{}) bool {
	switch v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return true
	}
	return false
}
