package render

import (
	"encoding/json"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

// parseFrontMatter extracts Hugo-style front matter from a markdown file and
// returns the parsed key-value map plus the remaining body.
//
// Supported delimiters:
//   - YAML:  --- ... ---
//   - TOML:  +++ ... +++  (parsed as a flat key = "value" format)
//   - JSON:  { ... }      (when the file starts with '{')
//
// If no front matter is detected the function returns an empty map and the
// original content unchanged.
func parseFrontMatter(raw string) (params map[string]interface{}, body string) {
	params = make(map[string]interface{})

	raw = strings.TrimLeft(raw, "\r\n")
	if raw == "" {
		return params, raw
	}

	// ── YAML front matter  ---…--- ────────────────────────────────────────────
	if strings.HasPrefix(raw, "---") {
		rest := raw[3:]
		// Skip optional newline right after the opening fence
		if len(rest) > 0 && rest[0] == '\n' {
			rest = rest[1:]
		} else if strings.HasPrefix(rest, "\r\n") {
			rest = rest[2:]
		}
		end := strings.Index(rest, "\n---")
		if end >= 0 {
			fm := rest[:end]
			body = rest[end+4:] // skip "\n---"
			// Skip trailing newline after closing fence
			body = strings.TrimLeft(body, "\r\n")
			_ = yaml.Unmarshal([]byte(fm), &params)
			return params, body
		}
	}

	// ── TOML front matter  +++…+++ ────────────────────────────────────────────
	if strings.HasPrefix(raw, "+++") {
		rest := raw[3:]
		if len(rest) > 0 && rest[0] == '\n' {
			rest = rest[1:]
		} else if strings.HasPrefix(rest, "\r\n") {
			rest = rest[2:]
		}
		end := strings.Index(rest, "\n+++")
		if end >= 0 {
			fm := rest[:end]
			body = strings.TrimLeft(rest[end+4:], "\r\n")
			// Use go-toml/v2 for full TOML support (tables, arrays, nested).
			// Fall back to the hand-rolled parser on parse error so that
			// simple single-line values still work even if the content is
			// not strictly valid TOML.
			if err := toml.Unmarshal([]byte(fm), &params); err != nil {
				params = parseTOMLFlat(fm)
			}
			return params, body
		}
	}

	// ── JSON front matter  {…} ────────────────────────────────────────────────
	if strings.HasPrefix(raw, "{") {
		// Find the matching closing brace (simple: first top-level '}').
		depth := 0
		end := -1
		for i, ch := range raw {
			switch ch {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					end = i
				}
			}
			if end >= 0 {
				break
			}
		}
		if end > 0 {
			fm := raw[:end+1]
			body = strings.TrimLeft(raw[end+1:], "\r\n")
			_ = json.Unmarshal([]byte(fm), &params)
			return params, body
		}
	}

	return params, raw
}

// parseTOMLFlat parses a minimal TOML subset: key = "value" or key = true/false/number.
// Full TOML tables ([section]) are not supported; this covers the common front-matter case.
func parseTOMLFlat(toml string) map[string]interface{} {
	m := make(map[string]interface{})
	for _, line := range strings.Split(toml, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if val == "" {
			continue
		}
		// Quoted string
		if (strings.HasPrefix(val, `"`) && strings.HasSuffix(val, `"`)) ||
			(strings.HasPrefix(val, `'`) && strings.HasSuffix(val, `'`)) {
			m[key] = val[1 : len(val)-1]
			continue
		}
		// Boolean
		if val == "true" {
			m[key] = true
			continue
		}
		if val == "false" {
			m[key] = false
			continue
		}
		// Array (very basic: ["a", "b"])
		if strings.HasPrefix(val, "[") {
			m[key] = val // store as string for now
			continue
		}
		// Number — try to keep as string for simplicity
		m[key] = val
	}
	return m
}
