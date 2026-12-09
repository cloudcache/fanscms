package manifest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFromDirPrefersManifestV2(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	body := `{
  "tenant_id": 2,
  "build_id": "build-v2",
  "entries": [
    {
      "route_path": "/posts/hello/",
      "content_id": 9,
      "public_path": "public/posts/hello/index.html",
      "blur_path": "protected/blur/posts/hello/index.html",
      "full_path": "protected/full/posts/hello/index.html",
      "visibility": "tier_required",
      "required_tier_level": 2,
      "supports_paid_once": false,
      "reserved_route": false
    },
    {
      "route_path": "/_cms/login",
      "reserved_route": true
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.v2.json"), []byte(body), 0o644); err != nil {
		t.Fatalf("write manifest.v2.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"tenant_id":1,"build_id":"legacy","entries":{"index.html":{"protected":false}}}`), 0o644); err != nil {
		t.Fatalf("write manifest.json: %v", err)
	}

	m, err := LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if m.BuildID != "build-v2" {
		t.Fatalf("build id = %q, want build-v2", m.BuildID)
	}
	entry := m.LookupEntry("/posts/hello/")
	if entry == nil {
		t.Fatalf("expected entry for /posts/hello/")
	}
	if !entry.Protected || entry.ContentID != 9 || entry.RequiredTierLevel != 2 {
		t.Fatalf("unexpected mapped entry: %+v", *entry)
	}
	if m.LookupEntry("/_cms/login") != nil {
		t.Fatalf("reserved route should not map into router manifest entries")
	}
}
