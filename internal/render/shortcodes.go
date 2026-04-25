package render

import (
	"fmt"
	"regexp"
	"strings"
)

// ---------------------------------------------------------------------------
// Built-in shortcode registry — available to ALL themes without any files.
// Theme-level shortcode templates (shortcodes/*.html) take priority when
// present; built-in shortcodes act as a universal fallback.
// ---------------------------------------------------------------------------

// builtinShortcode defines a shortcode that renders from Go code.
type builtinShortcode struct {
	// HasInner indicates the shortcode accepts inner content (paired tags).
	HasInner bool
	// Render produces HTML from args and optional inner content.
	Render func(args map[string]string, inner string) string
}

// builtinShortcodes is the global registry initialised at package init.
var builtinShortcodes = map[string]builtinShortcode{

	// ── Video ────────────────────────────────────────────────────────────
	// {{< video platform="youtube" id="dQw4w9WgXcQ" >}}
	// {{< video platform="bilibili" id="BV1xx411c7mD" >}}
	// {{< video platform="vimeo" id="123456" >}}
	// {{< video src="/uploads/demo.mp4" poster="/thumb.jpg" >}}
	"video": {Render: renderVideo},

	// {{< youtube id="dQw4w9WgXcQ" >}}  — shorthand
	"youtube": {Render: func(a map[string]string, _ string) string {
		a["platform"] = "youtube"
		return renderVideo(a, "")
	}},

	// {{< bilibili id="BV1xx411c7mD" page="1" >}}  — shorthand
	"bilibili": {Render: func(a map[string]string, _ string) string {
		a["platform"] = "bilibili"
		return renderVideo(a, "")
	}},

	// ── Figure ───────────────────────────────────────────────────────────
	// {{< figure src="/photo.jpg" caption="A nice photo" alt="photo" >}}
	"figure": {Render: func(a map[string]string, _ string) string {
		alt := pick(a["alt"], a["caption"], "image")
		width := ""
		if a["width"] != "" {
			width = fmt.Sprintf(` width="%s"`, a["width"])
		}
		cap := ""
		if a["caption"] != "" {
			cap = fmt.Sprintf("  <figcaption>%s</figcaption>\n", a["caption"])
		}
		cls := "figure"
		if a["class"] != "" {
			cls += " " + a["class"]
		}
		return fmt.Sprintf("<figure class=\"%s\">\n  <img src=\"%s\" alt=\"%s\"%s loading=\"lazy\">\n%s</figure>\n",
			cls, a["src"], alt, width, cap)
	}},

	// ── Callout / Admonition ─────────────────────────────────────────────
	// {{< callout type="warning" title="注意" >}}
	// Some important content here
	// {{< /callout >}}
	"callout": {HasInner: true, Render: func(a map[string]string, inner string) string {
		typ := pick(a["type"], "info")
		iconMap := map[string]string{
			"info":    `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>`,
			"warning": `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>`,
			"tip":     `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2"><path d="M9 18h6"/><path d="M10 22h4"/><path d="M12 2a7 7 0 0 0-4 12.7V17h8v-2.3A7 7 0 0 0 12 2z"/></svg>`,
			"danger":  `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2"><polygon points="7.86 2 16.14 2 22 7.86 22 16.14 16.14 22 7.86 22 2 16.14 2 7.86 7.86 2"/><line x1="15" y1="9" x2="9" y2="15"/><line x1="9" y1="9" x2="15" y2="15"/></svg>`,
		}
		icon := iconMap[typ]
		if icon == "" {
			icon = iconMap["info"]
		}
		titleHTML := ""
		if a["title"] != "" {
			titleHTML = fmt.Sprintf("  <div class=\"callout-title\">%s</div>\n", a["title"])
		}
		return fmt.Sprintf("<div class=\"callout callout--%s\">\n  <div class=\"callout-icon\">%s</div>\n%s  <div class=\"callout-body\">\n%s\n  </div>\n</div>\n",
			typ, icon, titleHTML, strings.TrimSpace(inner))
	}},

	// ── Button ───────────────────────────────────────────────────────────
	// {{< button url="/pricing" text="立即订阅" style="primary" >}}
	"button": {Render: func(a map[string]string, _ string) string {
		style := pick(a["style"], "primary")
		target := ""
		if a["target"] != "" {
			target = fmt.Sprintf(` target="%s"`, a["target"])
		}
		text := pick(a["text"], "Button")
		return fmt.Sprintf("<a class=\"btn btn--%s\" href=\"%s\"%s>%s</a>\n",
			style, a["url"], target, text)
	}},

	// ── Gallery ──────────────────────────────────────────────────────────
	// {{< gallery columns="3" >}}
	// ![](img1.jpg)
	// ![](img2.jpg)
	// {{< /gallery >}}
	"gallery": {HasInner: true, Render: func(a map[string]string, inner string) string {
		cols := pick(a["columns"], "3")
		return fmt.Sprintf("<div class=\"gallery gallery--cols-%s\">\n%s\n</div>\n",
			cols, strings.TrimSpace(inner))
	}},

	// ── Details / Accordion ──────────────────────────────────────────────
	// {{< details summary="点击展开" >}}
	// Hidden content here
	// {{< /details >}}
	"details": {HasInner: true, Render: func(a map[string]string, inner string) string {
		summary := pick(a["summary"], "Details")
		openAttr := ""
		if a["open"] == "true" {
			openAttr = " open"
		}
		return fmt.Sprintf("<details class=\"details\"%s>\n  <summary>%s</summary>\n  <div class=\"details-body\">\n%s\n  </div>\n</details>\n",
			openAttr, summary, strings.TrimSpace(inner))
	}},

	// ── Divider ──────────────────────────────────────────────────────────
	// {{< divider style="dashed" >}}
	"divider": {Render: func(a map[string]string, _ string) string {
		if a["style"] != "" {
			return fmt.Sprintf("<hr class=\"divider divider--%s\">\n", a["style"])
		}
		return "<hr class=\"divider\">\n"
	}},

	// ── Embed (generic iframe) ───────────────────────────────────────────
	// {{< embed url="https://codepen.io/..." title="Demo" >}}
	"embed": {Render: func(a map[string]string, _ string) string {
		title := pick(a["title"], "Embedded content")
		w := ""
		if a["width"] != "" {
			w = fmt.Sprintf(` width="%s"`, a["width"])
		}
		h := ""
		if a["height"] != "" {
			h = fmt.Sprintf(` height="%s"`, a["height"])
		}
		return fmt.Sprintf("<div class=\"embed-wrapper\">\n  <iframe src=\"%s\" frameborder=\"0\"%s%s allowfullscreen loading=\"lazy\" title=\"%s\"></iframe>\n</div>\n",
			a["url"], w, h, title)
	}},

	// ── Code block with title ────────────────────────────────────────────
	// {{< codeblock lang="go" title="main.go" >}}
	// func main() {}
	// {{< /codeblock >}}
	"codeblock": {HasInner: true, Render: func(a map[string]string, inner string) string {
		lang := pick(a["lang"], "")
		title := a["title"]
		titleHTML := ""
		if title != "" {
			titleHTML = fmt.Sprintf("  <div class=\"codeblock-title\">%s</div>\n", title)
		}
		return fmt.Sprintf("<div class=\"codeblock\">\n%s  <pre><code class=\"language-%s\">%s</code></pre>\n</div>\n",
			titleHTML, lang, strings.TrimSpace(inner))
	}},
}

// ---------------------------------------------------------------------------
// Video renderer (shared by video / youtube / bilibili shortcodes)
// ---------------------------------------------------------------------------

func renderVideo(a map[string]string, _ string) string {
	platform := strings.ToLower(a["platform"])
	id := a["id"]
	title := pick(a["title"], "Video")

	switch platform {
	case "youtube":
		return fmt.Sprintf(
			"<div class=\"video-embed video-embed--youtube\">\n"+
				"  <iframe src=\"https://www.youtube.com/embed/%s\" frameborder=\"0\" "+
				"allow=\"accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture\" "+
				"allowfullscreen loading=\"lazy\" title=\"%s\"></iframe>\n"+
				"</div>\n", id, title)

	case "bilibili":
		page := pick(a["page"], "1")
		return fmt.Sprintf(
			"<div class=\"video-embed video-embed--bilibili\">\n"+
				"  <iframe src=\"https://player.bilibili.com/player.html?bvid=%s&page=%s&high_quality=1\" "+
				"frameborder=\"0\" allowfullscreen loading=\"lazy\" title=\"%s\"></iframe>\n"+
				"</div>\n", id, page, title)

	case "vimeo":
		return fmt.Sprintf(
			"<div class=\"video-embed video-embed--vimeo\">\n"+
				"  <iframe src=\"https://player.vimeo.com/video/%s\" frameborder=\"0\" "+
				"allow=\"autoplay; fullscreen; picture-in-picture\" "+
				"allowfullscreen loading=\"lazy\" title=\"%s\"></iframe>\n"+
				"</div>\n", id, title)

	default:
		// Self-hosted / direct URL
		src := pick(a["src"], a["url"], "")
		if src == "" {
			return "<!-- video: missing src -->"
		}
		poster := ""
		if a["poster"] != "" {
			poster = fmt.Sprintf(` poster="%s"`, a["poster"])
		}
		vtype := pick(a["type"], "video/mp4")
		return fmt.Sprintf(
			"<div class=\"video-embed video-embed--native\">\n"+
				"  <video controls preload=\"metadata\"%s>\n"+
				"    <source src=\"%s\" type=\"%s\">\n"+
				"  </video>\n"+
				"</div>\n", poster, src, vtype)
	}
}

// ---------------------------------------------------------------------------
// Shortcode processor — replaces {{< name key=val >}} in markdown
// ---------------------------------------------------------------------------

var (
	// Self-closing: {{< name key="val" />}}  or  {{< name key="val" >}}
	scSelfCloseRE = regexp.MustCompile(`\{\{<\s*(\w+)((?:\s+[^\s/>][^\s/>]*(?:="[^"]*"|='[^']*'|=[^\s>]*)?)*)\s*/?>}}\s*`)
	// Paired opening: {{< name key="val" >}}
	scOpenRE = regexp.MustCompile(`\{\{<\s*(\w+)((?:\s+[^\s/>][^\s/>]*(?:="[^"]*"|='[^']*'|=[^\s>]*)?)*)\s*>\}\}`)
	// Paired closing: {{< /name >}}
	scCloseRE = regexp.MustCompile(`\{\{<\s*/(\w+)\s*>\}\}`)
	// key=value or key="value" or key='value'
	scArgRE = regexp.MustCompile(`(\w+)=(?:"([^"]*)"|'([^']*)'|(\S+))`)
)

// processShortcodes expands shortcodes in markdown content.
// Resolution order: theme shortcode template > built-in shortcode.
func (b *SSGBuilder) processShortcodes(content string, ctx interface{}) (string, error) {
	// 1. Process paired (block) shortcodes first — from end to preserve offsets.
	content = b.processPairedShortcodes(content, ctx)

	// 2. Process self-closing shortcodes.
	content = scSelfCloseRE.ReplaceAllStringFunc(content, func(match string) string {
		m := scSelfCloseRE.FindStringSubmatch(match)
		if len(m) < 3 {
			return match
		}
		name := m[1]
		args := parseScArgs(m[2])

		// Try theme template first
		if html, ok := b.tryThemeShortcode(name, args, "", ctx); ok {
			return html
		}
		// Try built-in
		if sc, ok := builtinShortcodes[name]; ok {
			return sc.Render(args, "")
		}
		return fmt.Sprintf("<!-- shortcode %q not found -->", name)
	})

	return content, nil
}

// processPairedShortcodes finds and expands paired shortcodes.
func (b *SSGBuilder) processPairedShortcodes(content string, ctx interface{}) string {
	// Find all opening tags
	opens := scOpenRE.FindAllStringSubmatchIndex(content, -1)
	if len(opens) == 0 {
		return content
	}

	// Work backwards to preserve offsets when replacing
	type pairedMatch struct {
		start int
		end   int
		name  string
		args  string
		inner string
	}

	var pairs []pairedMatch

	for i := len(opens) - 1; i >= 0; i-- {
		openIdx := opens[i]
		name := content[openIdx[2]:openIdx[3]]
		argsStr := ""
		if openIdx[4] >= 0 && openIdx[5] >= 0 {
			argsStr = content[openIdx[4]:openIdx[5]]
		}

		// Check if this name has a corresponding close tag after the open
		closePattern := regexp.MustCompile(`\{\{<\s*/` + regexp.QuoteMeta(name) + `\s*>\}\}`)
		rest := content[openIdx[1]:]
		closeLoc := closePattern.FindStringIndex(rest)
		if closeLoc == nil {
			// Not a paired shortcode — will be handled as self-closing
			continue
		}

		inner := rest[:closeLoc[0]]
		fullEnd := openIdx[1] + closeLoc[1]

		pairs = append(pairs, pairedMatch{
			start: openIdx[0],
			end:   fullEnd,
			name:  name,
			args:  argsStr,
			inner: inner,
		})
	}

	// Replace from end to start
	for _, p := range pairs {
		args := parseScArgs(p.args)
		var rendered string
		if html, ok := b.tryThemeShortcode(p.name, args, p.inner, ctx); ok {
			rendered = html
		} else if sc, ok := builtinShortcodes[p.name]; ok && sc.HasInner {
			rendered = sc.Render(args, p.inner)
		} else if sc, ok := builtinShortcodes[p.name]; ok {
			// Shortcode exists but doesn't expect inner — render without it
			rendered = sc.Render(args, "")
		} else {
			rendered = fmt.Sprintf("<!-- shortcode %q not found -->", p.name)
		}
		content = content[:p.start] + rendered + content[p.end:]
	}

	return content
}

// tryThemeShortcode tries to render using a theme-level shortcode template.
func (b *SSGBuilder) tryThemeShortcode(name string, args map[string]string, inner string, ctx interface{}) (string, bool) {
	tmplName := "shortcodes/" + name + ".html"
	if b.engine == nil || !b.engine.HasTemplate(tmplName) {
		return "", false
	}

	// Build context with args + Inner + Page (ctx) + Site (SiteContext alias).
	// ctx is *template.SiteContext when called from buildOneSinglePage.
	// Shortcode templates can access:
	//   .Site.LoginURL, .Site.SubscribeURL, .Site.TenantSlug, etc.
	//   .Page  — same value (backward compat)
	//   .tier, .Inner, and any other shortcode args as top-level keys.
	data := make(map[string]interface{}, len(args)+4)
	for k, v := range args {
		data[k] = v
	}
	if inner != "" {
		data["Inner"] = inner
	}
	data["Page"] = ctx
	data["Site"] = ctx // alias: ctx is *template.SiteContext at call site

	rendered, err := b.engine.Render(tmplName, data)
	if err != nil {
		return "", false
	}
	return rendered, true
}

// parseScArgs extracts key=value pairs from a shortcode argument string.
func parseScArgs(raw string) map[string]string {
	args := make(map[string]string)
	for _, m := range scArgRE.FindAllStringSubmatch(raw, -1) {
		key := m[1]
		val := m[2] // double-quoted
		if val == "" {
			val = m[3] // single-quoted
		}
		if val == "" {
			val = m[4] // unquoted
		}
		args[key] = val
	}
	return args
}

func pick(candidates ...string) string {
	for _, s := range candidates {
		if s != "" {
			return s
		}
	}
	return ""
}
