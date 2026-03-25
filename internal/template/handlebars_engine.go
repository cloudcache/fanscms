package template

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/aymerick/raymond"
)

// HandlebarsEngine implements the Engine interface using the raymond library
// for Ghost-compatible Handlebars template rendering.
type HandlebarsEngine struct {
	mu        sync.RWMutex
	templates map[string]*raymond.Template
	partials  map[string]string
	themePath string
}

// NewHandlebarsEngine creates a new Ghost-compatible Handlebars engine.
func NewHandlebarsEngine() *HandlebarsEngine {
	e := &HandlebarsEngine{
		templates: make(map[string]*raymond.Template),
		partials:  make(map[string]string),
	}
	e.registerGhostHelpers()
	return e
}

// registerGhostHelpers registers Ghost-compatible Handlebars helpers.
func (e *HandlebarsEngine) registerGhostHelpers() {
	// {{#foreach}} — iterate with @first, @last, @index, @number
	raymond.RegisterHelper("foreach", func(collection interface{}, options *raymond.Options) raymond.SafeString {
		v := reflect.ValueOf(collection)
		if !v.IsValid() {
			return raymond.SafeString(options.Inverse())
		}
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}
		if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
			return raymond.SafeString(options.Inverse())
		}
		n := v.Len()
		if n == 0 {
			return raymond.SafeString(options.Inverse())
		}

		var buf strings.Builder
		for i := 0; i < n; i++ {
			item := v.Index(i).Interface()
			data := map[string]interface{}{
				"@index":  i,
				"@number": i + 1,
				"@first":  i == 0,
				"@last":   i == n-1,
			}
			// Merge data into the item context if it's a map.
			ctx := map[string]interface{}{
				"this": item,
			}
			for k, val := range data {
				ctx[k] = val
			}
			buf.WriteString(options.FnWith(ctx))
		}
		return raymond.SafeString(buf.String())
	})

	// {{#has}} — check if a value contains/matches
	raymond.RegisterHelper("has", func(collection interface{}, value string, options *raymond.Options) raymond.SafeString {
		if collection == nil {
			return raymond.SafeString(options.Inverse())
		}
		s := fmt.Sprint(collection)
		if strings.Contains(s, value) {
			return raymond.SafeString(options.Fn())
		}
		return raymond.SafeString(options.Inverse())
	})

	// {{#is}} — equality check
	raymond.RegisterHelper("is", func(a, b interface{}, options *raymond.Options) raymond.SafeString {
		if fmt.Sprint(a) == fmt.Sprint(b) {
			return raymond.SafeString(options.Fn())
		}
		return raymond.SafeString(options.Inverse())
	})

	// {{date}} — format a date
	raymond.RegisterHelper("date", func(d interface{}, options *raymond.Options) string {
		format := options.HashStr("format")
		if format == "" {
			format = "2006-01-02"
		}
		switch t := d.(type) {
		case time.Time:
			return t.Format(format)
		case string:
			parsed, err := time.Parse(time.RFC3339, t)
			if err != nil {
				return t
			}
			return parsed.Format(format)
		default:
			return fmt.Sprint(d)
		}
	})

	// {{url}} — output an item's URL
	raymond.RegisterHelper("url", func(options *raymond.Options) string {
		ctx := options.Ctx()
		if ctx == nil {
			return ""
		}
		v := reflect.ValueOf(ctx)
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}
		if v.Kind() == reflect.Map {
			slug := v.MapIndex(reflect.ValueOf("Slug"))
			if slug.IsValid() {
				return "/" + fmt.Sprint(slug.Interface())
			}
		}
		if v.Kind() == reflect.Struct {
			f := v.FieldByName("Slug")
			if f.IsValid() {
				return "/" + f.String()
			}
		}
		return ""
	})

	// {{img_url}} — output an image URL, optionally with size parameter
	raymond.RegisterHelper("img_url", func(url interface{}, options *raymond.Options) string {
		if url == nil {
			return ""
		}
		u := fmt.Sprint(url)
		size := options.HashStr("size")
		if size != "" {
			// Append size parameter for image CDN compatibility.
			if strings.Contains(u, "?") {
				return u + "&size=" + size
			}
			return u + "?size=" + size
		}
		return u
	})

	// {{content}} — output page content
	raymond.RegisterHelper("content", func(options *raymond.Options) raymond.SafeString {
		ctx := options.Ctx()
		if ctx == nil {
			return ""
		}
		v := reflect.ValueOf(ctx)
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}
		if v.Kind() == reflect.Struct {
			f := v.FieldByName("Content")
			if f.IsValid() {
				return raymond.SafeString(fmt.Sprint(f.Interface()))
			}
		}
		if v.Kind() == reflect.Map {
			mv := v.MapIndex(reflect.ValueOf("Content"))
			if mv.IsValid() {
				return raymond.SafeString(fmt.Sprint(mv.Interface()))
			}
		}
		return ""
	})

	// {{excerpt}} — output page excerpt
	raymond.RegisterHelper("excerpt", func(options *raymond.Options) string {
		ctx := options.Ctx()
		if ctx == nil {
			return ""
		}
		v := reflect.ValueOf(ctx)
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}
		if v.Kind() == reflect.Struct {
			f := v.FieldByName("Excerpt")
			if f.IsValid() {
				return f.String()
			}
		}
		return ""
	})

	// {{tags}} — output tags for a post
	raymond.RegisterHelper("tags", func(options *raymond.Options) raymond.SafeString {
		ctx := options.Ctx()
		if ctx == nil {
			return ""
		}
		v := reflect.ValueOf(ctx)
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}

		var tags []TagContext
		if v.Kind() == reflect.Struct {
			f := v.FieldByName("Tags")
			if f.IsValid() {
				if t, ok := f.Interface().([]TagContext); ok {
					tags = t
				}
			}
		}

		separator := options.HashStr("separator")
		if separator == "" {
			separator = ", "
		}
		prefix := options.HashStr("prefix")
		suffix := options.HashStr("suffix")

		var names []string
		for _, tag := range tags {
			names = append(names, fmt.Sprintf(`<a href="/tag/%s/">%s</a>`, tag.Slug, tag.Name))
		}
		if len(names) == 0 {
			return ""
		}
		return raymond.SafeString(prefix + strings.Join(names, separator) + suffix)
	})

	// {{authors}} — output authors for a post
	raymond.RegisterHelper("authors", func(options *raymond.Options) raymond.SafeString {
		ctx := options.Ctx()
		if ctx == nil {
			return ""
		}
		v := reflect.ValueOf(ctx)
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}
		if v.Kind() == reflect.Struct {
			f := v.FieldByName("Author")
			if f.IsValid() {
				if author, ok := f.Interface().(AuthorContext); ok {
					return raymond.SafeString(fmt.Sprintf(
						`<a href="/author/%s/">%s</a>`,
						author.Username, author.DisplayName,
					))
				}
			}
		}
		return ""
	})

	// {{pagination}} — output pagination HTML
	raymond.RegisterHelper("pagination", func(options *raymond.Options) raymond.SafeString {
		ctx := options.Ctx()
		if ctx == nil {
			return ""
		}
		v := reflect.ValueOf(ctx)
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}
		var pag Paginator
		if v.Kind() == reflect.Struct {
			f := v.FieldByName("Paginator")
			if f.IsValid() {
				if p, ok := f.Interface().(Paginator); ok {
					pag = p
				}
			}
		}

		var buf strings.Builder
		buf.WriteString(`<nav class="pagination">`)
		if pag.HasPrev {
			buf.WriteString(fmt.Sprintf(`<a class="pagination-prev" href="%s">Prev</a>`, pag.PrevURL))
		}
		for _, p := range pag.Pages {
			if p.IsCurrent {
				buf.WriteString(fmt.Sprintf(`<span class="pagination-current">%d</span>`, p.Number))
			} else {
				buf.WriteString(fmt.Sprintf(`<a href="%s">%d</a>`, p.URL, p.Number))
			}
		}
		if pag.HasNext {
			buf.WriteString(fmt.Sprintf(`<a class="pagination-next" href="%s">Next</a>`, pag.NextURL))
		}
		buf.WriteString(`</nav>`)
		return raymond.SafeString(buf.String())
	})

	// {{ghost_head}} — output head meta tags
	raymond.RegisterHelper("ghost_head", func(options *raymond.Options) raymond.SafeString {
		ctx := options.Ctx()
		if ctx == nil {
			return ""
		}
		v := reflect.ValueOf(ctx)
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}
		var site *SiteContext
		if v.Kind() == reflect.Struct {
			f := v.FieldByName("Site")
			if f.IsValid() {
				if s, ok := f.Interface().(*SiteContext); ok {
					site = s
				}
			}
		}
		if site == nil {
			return ""
		}
		return raymond.SafeString(fmt.Sprintf(
			`<meta name="description" content="%s">`+"\n"+
				`<link rel="canonical" href="%s">`,
			site.Description, site.BaseURL,
		))
	})

	// {{ghost_foot}} — output footer scripts
	raymond.RegisterHelper("ghost_foot", func(options *raymond.Options) raymond.SafeString {
		return raymond.SafeString(`<!-- Ghost footer scripts -->`)
	})

	// {{body_class}} — generate body CSS classes
	raymond.RegisterHelper("body_class", func(options *raymond.Options) string {
		ctx := options.Ctx()
		if ctx == nil {
			return ""
		}
		v := reflect.ValueOf(ctx)
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}

		var classes []string

		// Check if this is a page or list context.
		if v.Kind() == reflect.Struct {
			typeField := v.FieldByName("Type")
			if typeField.IsValid() && typeField.Kind() == reflect.String {
				t := typeField.String()
				if t != "" {
					classes = append(classes, t+"-template")
				}
			}
			// Check for taxonomy context (list page).
			taxField := v.FieldByName("Taxonomy")
			if taxField.IsValid() && taxField.Kind() == reflect.String {
				tax := taxField.String()
				if tax != "" {
					classes = append(classes, "tag-template")
				}
			}
			pagesField := v.FieldByName("Pages")
			if pagesField.IsValid() {
				classes = append(classes, "home-template")
			}
		}

		if len(classes) == 0 {
			classes = append(classes, "post-template")
		}
		return strings.Join(classes, " ")
	})

	// {{post_class}} — generate post CSS classes
	raymond.RegisterHelper("post_class", func(options *raymond.Options) string {
		ctx := options.Ctx()
		if ctx == nil {
			return "post"
		}
		v := reflect.ValueOf(ctx)
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}
		classes := []string{"post"}
		if v.Kind() == reflect.Struct {
			typeField := v.FieldByName("Type")
			if typeField.IsValid() && typeField.Kind() == reflect.String {
				t := typeField.String()
				if t != "" {
					classes = append(classes, "post-type-"+t)
				}
			}
			// Add tag classes.
			tagsField := v.FieldByName("Tags")
			if tagsField.IsValid() {
				if tags, ok := tagsField.Interface().([]TagContext); ok {
					for _, tag := range tags {
						classes = append(classes, "tag-"+tag.Slug)
					}
				}
			}
		}
		return strings.Join(classes, " ")
	})
}

// ---------------------------------------------------------------------------
// Engine interface implementation
// ---------------------------------------------------------------------------

// LoadTheme loads .hbs templates from the theme directory and registers partials.
func (e *HandlebarsEngine) LoadTheme(themePath string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.themePath = themePath
	e.templates = make(map[string]*raymond.Template)
	e.partials = make(map[string]string)

	// First pass: collect partials.
	partialsDir := filepath.Join(themePath, "partials")
	if info, err := os.Stat(partialsDir); err == nil && info.IsDir() {
		err := filepath.WalkDir(partialsDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || filepath.Ext(path) != ".hbs" {
				return nil
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return fmt.Errorf("reading partial %s: %w", path, readErr)
			}
			name, _ := filepath.Rel(partialsDir, path)
			name = filepath.ToSlash(name)
			name = strings.TrimSuffix(name, ".hbs")
			e.partials[name] = string(data)
			return nil
		})
		if err != nil {
			return fmt.Errorf("walking partials dir: %w", err)
		}
	}

	// Register all partials with raymond.
	for name, content := range e.partials {
		raymond.RegisterPartial(name, content)
	}

	// Second pass: load all .hbs templates (excluding partials).
	err := filepath.WalkDir(themePath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".hbs" {
			return nil
		}

		relPath, _ := filepath.Rel(themePath, path)
		relPath = filepath.ToSlash(relPath)

		// Skip partials — already loaded.
		if strings.HasPrefix(relPath, "partials/") {
			return nil
		}

		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return fmt.Errorf("reading %s: %w", relPath, readErr)
		}

		tmpl, parseErr := raymond.Parse(string(data))
		if parseErr != nil {
			return fmt.Errorf("parsing %s: %w", relPath, parseErr)
		}

		// Store by relative path without extension, and also with extension.
		name := strings.TrimSuffix(relPath, ".hbs")
		e.templates[name] = tmpl
		e.templates[relPath] = tmpl

		return nil
	})
	if err != nil {
		return fmt.Errorf("walking theme dir: %w", err)
	}

	return nil
}

// Render renders a template by name with the given context.
func (e *HandlebarsEngine) Render(name string, ctx interface{}) (string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	tmpl, ok := e.templates[name]
	if !ok {
		// Try with .hbs extension.
		tmpl, ok = e.templates[name+".hbs"]
	}
	if !ok {
		return "", fmt.Errorf("template %q not found", name)
	}

	result, err := tmpl.Exec(ctx)
	if err != nil {
		return "", fmt.Errorf("executing template %q: %w", name, err)
	}
	return result, nil
}

// RenderString parses and executes a one-off template string.
func (e *HandlebarsEngine) RenderString(tmplStr string, ctx interface{}) (string, error) {
	tmpl, err := raymond.Parse(tmplStr)
	if err != nil {
		return "", fmt.Errorf("parsing inline template: %w", err)
	}
	result, execErr := tmpl.Exec(ctx)
	if execErr != nil {
		return "", fmt.Errorf("executing inline template: %w", execErr)
	}
	return result, nil
}

// HasTemplate checks if a template with the given name exists.
func (e *HandlebarsEngine) HasTemplate(name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if _, ok := e.templates[name]; ok {
		return true
	}
	_, ok := e.templates[name+".hbs"]
	return ok
}

// RegisterFunc registers a custom Handlebars helper.
func (e *HandlebarsEngine) RegisterFunc(name string, fn interface{}) {
	raymond.RegisterHelper(name, fn)
}
