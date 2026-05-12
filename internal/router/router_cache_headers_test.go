package router

import (
	"net/http"
	"testing"
)

func TestApplyProtectedPageCacheHeaders(t *testing.T) {
	t.Parallel()

	h := http.Header{}
	applyProtectedPageCacheHeaders(h)

	if got := h.Get("Cache-Control"); got != "private, no-store, max-age=0" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := h.Get("Pragma"); got != "no-cache" {
		t.Fatalf("Pragma = %q", got)
	}

	vary := h.Values("Vary")
	if len(vary) != 2 {
		t.Fatalf("Vary values = %v, want 2 entries", vary)
	}

	applyProtectedPageCacheHeaders(h)
	if len(h.Values("Vary")) != 2 {
		t.Fatalf("Vary values duplicated after reapply: %v", h.Values("Vary"))
	}
}
