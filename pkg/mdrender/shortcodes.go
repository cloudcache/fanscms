package mdrender

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

var (
	platformShortcodeRE = regexp.MustCompile(`\{\{<\s*(video|youtube|bilibili)((?:\s+[^\s/>][^\s/>]*(?:="[^"]*"|='[^']*'|=[^\s>]*)?)*)\s*/?>}}\s*`)
	platformArgRE       = regexp.MustCompile(`(\w+)=(?:"([^"]*)"|'([^']*)'|(\S+))`)
)

// ExpandPlatformShortcodes converts the platform's built-in media shortcodes
// into raw HTML so API previews and React markdown pages render the same media
// that Hugo renders for the static site.
func ExpandPlatformShortcodes(raw string) string {
	if raw == "" {
		return raw
	}
	return platformShortcodeRE.ReplaceAllStringFunc(raw, func(match string) string {
		parts := platformShortcodeRE.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		name := strings.ToLower(parts[1])
		args := parsePlatformShortcodeArgs(parts[2])
		if name == "youtube" || name == "bilibili" {
			args["platform"] = name
		}
		return renderPlatformVideo(args)
	})
}

func parsePlatformShortcodeArgs(raw string) map[string]string {
	args := make(map[string]string)
	for _, m := range platformArgRE.FindAllStringSubmatch(raw, -1) {
		val := m[2]
		if val == "" {
			val = m[3]
		}
		if val == "" {
			val = m[4]
		}
		args[m[1]] = val
	}
	return args
}

func renderPlatformVideo(args map[string]string) string {
	platform := strings.ToLower(args["platform"])
	id := escapeAttr(args["id"])
	title := escapeAttr(firstNonEmpty(args["title"], "Video"))

	switch platform {
	case "youtube":
		if id == "" {
			return "<!-- video: missing id -->"
		}
		return fmt.Sprintf(`<div class="video-embed video-embed--youtube">
  <iframe src="https://www.youtube.com/embed/%s" frameborder="0" allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture" allowfullscreen loading="lazy" title="%s"></iframe>
</div>
`, id, title)
	case "bilibili":
		if id == "" {
			return "<!-- video: missing id -->"
		}
		page := escapeAttr(firstNonEmpty(args["page"], "1"))
		return fmt.Sprintf(`<div class="video-embed video-embed--bilibili">
  <iframe src="https://player.bilibili.com/player.html?bvid=%s&amp;page=%s&amp;high_quality=1" frameborder="0" allowfullscreen loading="lazy" title="%s"></iframe>
</div>
`, id, page, title)
	case "vimeo":
		if id == "" {
			return "<!-- video: missing id -->"
		}
		return fmt.Sprintf(`<div class="video-embed video-embed--vimeo">
  <iframe src="https://player.vimeo.com/video/%s" frameborder="0" allow="autoplay; fullscreen; picture-in-picture" allowfullscreen loading="lazy" title="%s"></iframe>
</div>
`, id, title)
	default:
		src := escapeAttr(withMediaCacheVersion(firstNonEmpty(args["src"], args["url"])))
		if src == "" {
			return "<!-- video: missing src -->"
		}
		poster := ""
		if args["poster"] != "" {
			poster = fmt.Sprintf(` poster="%s"`, escapeAttr(args["poster"]))
		}
		typ := escapeAttr(firstNonEmpty(args["type"], "video/mp4"))
		return fmt.Sprintf(`<div class="video-embed video-embed--native">
  <video controls preload="metadata"%s>
    <source src="%s" type="%s">
  </video>
</div>
`, poster, src, typ)
	}
}

func escapeAttr(raw string) string {
	return html.EscapeString(raw)
}

func firstNonEmpty(candidates ...string) string {
	for _, candidate := range candidates {
		if candidate != "" {
			return candidate
		}
	}
	return ""
}

func withMediaCacheVersion(src string) string {
	if src == "" || !strings.Contains(src, "/api/v1/media/") || strings.Contains(src, "?") {
		return src
	}
	return src + "?v=1"
}
