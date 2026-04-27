package template

// go_engine_resources.go — Hugo resource pipeline stubs
//
// Hugo themes commonly use:
//
//	{{ $css := resources.Get "css/main.scss" | toCSS | fingerprint }}
//	<link href="{{ $css.RelPermalink }}" integrity="{{ $css.Data.Integrity }}">
//
//	{{ $js := js.Build "js/app.js" }}
//	<script src="{{ $js.RelPermalink }}"></script>
//
// Full Sass/ESBuild compilation is out of scope.  These stubs make such
// templates execute without panicking:
//
//   - resources.Get / resources.GetMatch / resources.FromString →  ResourceStub
//   - resources.Concat / resources.ExecuteAsTemplate            →  ResourceStub
//   - resources.Fingerprint / Fingerprint (flat alias)          →  ResourceStub with Data.Integrity
//   - resources.Minify / Minify (flat alias)                    →  pass-through ResourceStub
//   - resources.ToCSS / toCSS (flat alias)                      →  pass-through ResourceStub
//   - js.Build                                                  →  ResourceStub
//
// All stubs attempt to load the named file from {themePath}/static/ so that
// .RelPermalink returns the correct URL even for non-processed assets, and
// fingerprint can compute a real SRI hash when the file exists.

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path"
	"path/filepath"
	"strings"

	gotemplate "html/template"
)

// ---------------------------------------------------------------------------
// ResourceStub — public Hugo-compatible resource type
// ---------------------------------------------------------------------------

// ResourceStub is the value returned by all resource pipeline functions.
// All fields are exported so Go html/template can access them directly.
//
// Common template patterns that work with this stub:
//
//	{{ $r.RelPermalink }}      → URL string
//	{{ $r.Permalink }}         → absolute URL
//	{{ $r.Data.Integrity }}    → SRI hash (populated by Fingerprint; "" when file not found)
//	{{ $r.MediaType.Type }}    → MIME type string (e.g. "text/css")
//	{{ $r.Name }}              → original resource name / path argument
//
// Content type is context-sensitive so Go's html/template auto-escaping
// renders it correctly regardless of where the template places it:
//
//	CSS resource  → gotemplate.CSS   (safe inside <style>…</style>)
//	JS resource   → gotemplate.JS    (safe inside <script>…</script>)
//	other         → gotemplate.HTML  (safe HTML fragment)
type ResourceStub struct {
	Name         string
	Title        string
	RelPermalink string
	Permalink    string
	MediaType    ResourceMediaType
	Data         ResourceData
	Content      interface{} // gotemplate.CSS | gotemplate.JS | gotemplate.HTML

	// rawContent is the raw bytes loaded from disk, used internally for
	// fingerprint hash computation.  Not exported — templates use .Content.
	rawContent []byte
}

// ResourceMediaType mirrors Hugo's resource.MediaType.
type ResourceMediaType struct {
	Type     string // full MIME type, e.g. "text/css"
	MainType string // e.g. "text"
	SubType  string // e.g. "css"
}

// ResourceData carries integrity and other metadata set by pipeline transforms.
type ResourceData struct {
	// Integrity is the Subresource Integrity (SRI) hash string.
	// Format: "sha256-<base64>" — populated by Fingerprint(); empty otherwise.
	Integrity string
}

// ---------------------------------------------------------------------------
// Namespace structs
// ---------------------------------------------------------------------------

// resourcesFuncs is the namespace object for {{ resources.X }} calls.
type resourcesFuncs struct{ engine *GoEngine }

// jsFuncs is the namespace object for {{ js.X }} calls.
type jsFuncs struct{ engine *GoEngine }

// ---------------------------------------------------------------------------
// resources.Get / resources.GetMatch
// ---------------------------------------------------------------------------

// Get returns a ResourceStub for the named asset.  It mirrors Hugo's
// resources.Get: the name is relative to the theme's assets directory.
//
// If the file exists in {themePath}/static/, its content is loaded so that
// Fingerprint can produce a real SRI hash.  In all cases RelPermalink is
// set to "/{name}" so templates produce valid (if unprocessed) URLs.
func (ns *resourcesFuncs) Get(name string) (ResourceStub, error) {
	return ns.engine.makeResourceStub(name), nil
}

// GetMatch returns a stub for the first file matching the glob pattern.
// In stub mode we cannot enumerate the filesystem, so we treat the pattern as
// a literal path (the most common usage is `resources.GetMatch "css/*.css"`).
func (ns *resourcesFuncs) GetMatch(pattern string) (ResourceStub, error) {
	return ns.engine.makeResourceStub(pattern), nil
}

// ---------------------------------------------------------------------------
// resources.FromString
// ---------------------------------------------------------------------------

// FromString wraps a string as a ResourceStub with the given target path.
// Hugo themes use this to create virtual resources:
//
//	{{ $style := resources.FromString "inline.css" ".body{color:red}" }}
func (ns *resourcesFuncs) FromString(targetPath, content string) (ResourceStub, error) {
	raw := []byte(content)
	stub := ns.engine.makeResourceStub(targetPath)
	stub.rawContent = raw
	stub.Content = safeContent(stub.MediaType, raw)
	return stub, nil
}

// ---------------------------------------------------------------------------
// resources.Concat
// ---------------------------------------------------------------------------

// Concat concatenates multiple resources into a single stub.
// The first resource's path is used for the output RelPermalink.
func (ns *resourcesFuncs) Concat(targetPath string, resources ...interface{}) (ResourceStub, error) {
	stub := ns.engine.makeResourceStub(targetPath)
	var combined strings.Builder
	for _, r := range resources {
		if rs, ok := r.(ResourceStub); ok {
			combined.Write(rs.rawContent)
		}
	}
	raw := []byte(combined.String())
	stub.rawContent = raw
	stub.Content = safeContent(stub.MediaType, raw)
	return stub, nil
}

// ---------------------------------------------------------------------------
// resources.ExecuteAsTemplate
// ---------------------------------------------------------------------------

// ExecuteAsTemplate is a stub that returns the resource unchanged.
// Real Hugo renders the resource content as a Go template with the given ctx;
// in stub mode the raw content is preserved without execution.
func (ns *resourcesFuncs) ExecuteAsTemplate(ctx interface{}, name string) (ResourceStub, error) {
	return ns.engine.makeResourceStub(name), nil
}

// ---------------------------------------------------------------------------
// Pipeline transforms: Fingerprint / Minify / ToCSS
//
// These are registered both on the namespace (resources.Fingerprint $r) and
// as flat template functions ({{ $r | fingerprint }}).  Go template pipe
// appends the piped value as the last argument, so all call forms work:
//
//   {{ $r | fingerprint }}              → fingerprint($r)
//   {{ $r | fingerprint "sha384" }}     → fingerprint("sha384", $r)  — future
//   {{ resources.Fingerprint $r }}      → resources.Fingerprint($r)
// ---------------------------------------------------------------------------

// Fingerprint computes a Subresource Integrity hash for the resource and
// appends a content hash to the RelPermalink for cache-busting.
//
// Algorithm: sha256 (only supported algorithm in stub; others silently fall
// back to sha256).  When the resource has no raw content (file not found),
// the stub is returned unchanged with an empty Integrity string.
func (ns *resourcesFuncs) Fingerprint(args ...interface{}) (ResourceStub, error) {
	return funcFingerprint(args...)
}

// Minify is a pass-through stub (no actual minification).
func (ns *resourcesFuncs) Minify(r ResourceStub) (ResourceStub, error) {
	return r, nil
}

// ToCSS is a pass-through stub (no Sass compilation).
// The resource RelPermalink suffix is changed from .scss/.sass to .css so
// that `<link href="{{ $css.RelPermalink }}">` produces a valid .css URL.
func (ns *resourcesFuncs) ToCSS(args ...interface{}) (ResourceStub, error) {
	return funcToCSS(args...)
}

// ---------------------------------------------------------------------------
// js.Build
// ---------------------------------------------------------------------------

// Build returns a stub for the given JavaScript entry point.
// No actual bundling is performed; RelPermalink is set to "/{name}" as-is.
func (ns *jsFuncs) Build(args ...interface{}) (ResourceStub, error) {
	name := ""
	for _, a := range args {
		if s, ok := a.(string); ok {
			name = s
			break
		}
	}
	return ns.engine.makeResourceStub(name), nil
}

// ---------------------------------------------------------------------------
// Flat template function implementations
// ---------------------------------------------------------------------------

// funcFingerprint is the implementation behind both the flat `fingerprint`
// template function and resources.Fingerprint.  It accepts variadic args so
// that both `{{ $r | fingerprint }}` and `{{ $r | fingerprint "sha256" }}`
// work (Go template pipe appends the piped value as the last argument).
func funcFingerprint(args ...interface{}) (ResourceStub, error) {
	r, ok := lastResourceStub(args)
	if !ok {
		return ResourceStub{}, nil // graceful: unknown input → empty stub
	}
	if len(r.rawContent) == 0 {
		return r, nil // no content to hash
	}
	sum := sha256.Sum256(r.rawContent)
	b64 := base64.StdEncoding.EncodeToString(sum[:])
	r.Data.Integrity = "sha256-" + b64

	// Cache-bust the URL: insert a short hex fragment before the extension.
	// E.g. "/css/main.css" → "/css/main.abc12345.css"
	ext := path.Ext(r.RelPermalink)
	base := strings.TrimSuffix(r.RelPermalink, ext)
	shortHash := b64[:8] // first 8 chars of base64 ≈ 48 bits of entropy
	r.RelPermalink = base + "." + shortHash + ext
	return r, nil
}

// funcToCSS changes the extension of the RelPermalink from .scss/.sass to .css
// and is otherwise a pass-through.
func funcToCSS(args ...interface{}) (ResourceStub, error) {
	r, ok := lastResourceStub(args)
	if !ok {
		return ResourceStub{}, nil
	}
	// Rewrite .scss / .sass → .css
	ext := strings.ToLower(path.Ext(r.RelPermalink))
	if ext == ".scss" || ext == ".sass" {
		base := strings.TrimSuffix(r.RelPermalink, path.Ext(r.RelPermalink))
		r.RelPermalink = base + ".css"
		r.Permalink = strings.TrimSuffix(r.Permalink, path.Ext(r.Permalink)) + ".css"
		r.Name = strings.TrimSuffix(r.Name, path.Ext(r.Name)) + ".css"
		r.MediaType = resourceMediaTypeFor(r.RelPermalink)
	}
	return r, nil
}

// funcMinify is a no-op pass-through stub.
func funcMinify(args ...interface{}) (ResourceStub, error) {
	r, ok := lastResourceStub(args)
	if !ok {
		return ResourceStub{}, nil
	}
	return r, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// makeResourceStub constructs a ResourceStub for the given asset name.
// It attempts to load the file from {themePath}/static/{name} so that
// Fingerprint can compute a real SRI hash and Content is available.
func (e *GoEngine) makeResourceStub(name string) ResourceStub {
	name = strings.TrimLeft(path.Clean("/"+strings.TrimLeft(name, "/")), "/")
	relPermalink := "/" + name

	mt := resourceMediaTypeFor(name)

	stub := ResourceStub{
		Name:         name,
		Title:        path.Base(name),
		RelPermalink: relPermalink,
		Permalink:    strings.TrimRight(e.baseURL, "/") + relPermalink,
		MediaType:    mt,
	}

	// Attempt to load from theme static directory.
	// Read under a lock to respect concurrent Render calls.
	e.mu.RLock()
	themePath := e.themePath
	e.mu.RUnlock()

	if themePath != "" {
		diskPath := filepath.Join(themePath, "static", filepath.FromSlash(name))
		if data, err := os.ReadFile(diskPath); err == nil {
			stub.rawContent = data
			stub.Content = safeContent(mt, data)
		}
	}
	return stub
}

// safeContent wraps raw bytes in the Go template type appropriate for the
// resource's media type so that html/template's context-aware escaping renders
// the content correctly:
//
//   - CSS resources inside <style> tags → gotemplate.CSS
//   - JS resources inside <script> tags → gotemplate.JS
//   - everything else                   → gotemplate.HTML
func safeContent(mt ResourceMediaType, data []byte) interface{} {
	switch mt.MainType {
	case "text":
		if mt.SubType == "css" {
			return gotemplate.CSS(data)
		}
	case "application":
		if mt.SubType == "javascript" {
			return gotemplate.JS(data)
		}
	}
	return gotemplate.HTML(data)
}

// resourceMediaTypeFor returns a ResourceMediaType inferred from the file
// extension.  Covers the most common Hugo asset types.
func resourceMediaTypeFor(name string) ResourceMediaType {
	ext := strings.ToLower(path.Ext(name))
	var full, main, sub string
	switch ext {
	case ".css", ".scss", ".sass":
		full, main, sub = "text/css", "text", "css"
	case ".js", ".mjs", ".jsx", ".ts", ".tsx":
		full, main, sub = "application/javascript", "application", "javascript"
	case ".json":
		full, main, sub = "application/json", "application", "json"
	case ".svg":
		full, main, sub = "image/svg+xml", "image", "svg+xml"
	case ".png":
		full, main, sub = "image/png", "image", "png"
	case ".jpg", ".jpeg":
		full, main, sub = "image/jpeg", "image", "jpeg"
	case ".gif":
		full, main, sub = "image/gif", "image", "gif"
	case ".webp":
		full, main, sub = "image/webp", "image", "webp"
	case ".woff", ".woff2":
		full, main, sub = "font/woff2", "font", "woff2"
	case ".html":
		full, main, sub = "text/html", "text", "html"
	case ".xml":
		full, main, sub = "application/xml", "application", "xml"
	default:
		full, main, sub = "application/octet-stream", "application", "octet-stream"
	}
	return ResourceMediaType{Type: full, MainType: main, SubType: sub}
}

// lastResourceStub extracts the last ResourceStub from a variadic args slice.
// This lets flat functions handle both direct calls and pipe calls:
//
//	{{ fingerprint $res }}         → args = [$res]
//	{{ $res | fingerprint }}       → args = [$res]
//	{{ $res | fingerprint "sha256" }} → args = ["sha256", $res]  (pipe appends last)
func lastResourceStub(args []interface{}) (ResourceStub, bool) {
	for i := len(args) - 1; i >= 0; i-- {
		if r, ok := args[i].(ResourceStub); ok {
			return r, true
		}
	}
	return ResourceStub{}, false
}

// registerResourceFuncs adds all resource pipeline stubs to the engine's FuncMap.
// Called from registerBuiltinFuncs.
func (e *GoEngine) registerResourceFuncs() {
	// Namespaces
	e.funcMap["resources"] = func() interface{} { return &resourcesFuncs{engine: e} }
	e.funcMap["js"] = func() interface{} { return &jsFuncs{engine: e} }

	// Flat pipe-compatible aliases — the most common usage in Hugo themes.
	e.funcMap["fingerprint"] = funcFingerprint
	e.funcMap["toCSS"] = funcToCSS
	e.funcMap["minify"] = funcMinify

	// Hugo also exposes these under "css" in some older themes.
	e.funcMap["css"] = funcToCSS
}
