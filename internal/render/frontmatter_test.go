package render

import (
	"testing"
)

func TestParseFrontMatterYAML(t *testing.T) {
	raw := `---
title: My Post
draft: false
tags:
  - go
  - cms
---
# Hello

Body text here.`

	params, body := parseFrontMatter(raw)

	if params["title"] != "My Post" {
		t.Errorf("title: got %v", params["title"])
	}
	if _, ok := params["tags"]; !ok {
		t.Error("tags missing from params")
	}
	if len(body) == 0 || body[0] != '#' {
		t.Errorf("body should start with '#', got: %q", body[:20])
	}
}

func TestParseFrontMatterTOML(t *testing.T) {
	raw := `+++
title = "TOML Post"
draft = false
+++

Content here.`

	params, body := parseFrontMatter(raw)

	if params["title"] != "TOML Post" {
		t.Errorf("title: got %v", params["title"])
	}
	if !contains(body, "Content here") {
		t.Errorf("body missing content: %q", body)
	}
}

func TestParseFrontMatterNone(t *testing.T) {
	raw := `# Plain markdown

No front matter here.`
	params, body := parseFrontMatter(raw)
	if len(params) != 0 {
		t.Errorf("expected empty params, got %v", params)
	}
	if body != raw {
		t.Errorf("body should equal raw when no front matter")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(s) > 0 && containsStr(s, sub))
}

func containsStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
