package tenantctx

import (
	"context"
	"testing"
)

func TestWithFrom(t *testing.T) {
	ctx := With(context.Background(), 42)
	if id, ok := From(ctx); !ok || id != 42 {
		t.Fatalf("From = (%d,%v), want (42,true)", id, ok)
	}
}

func TestFrom_AbsentAndZero(t *testing.T) {
	if _, ok := From(context.Background()); ok {
		t.Fatal("empty context should have no tenant")
	}
	if _, ok := From(With(context.Background(), 0)); ok {
		t.Fatal("tenant id 0 must be treated as absent")
	}
	if _, ok := From(context.TODO()); ok {
		t.Fatal("nil-ish context should have no tenant")
	}
}

func TestBypass(t *testing.T) {
	if IsBypassed(context.Background()) {
		t.Fatal("default not bypassed")
	}
	if !IsBypassed(WithBypass(context.Background())) {
		t.Fatal("WithBypass should set bypass")
	}
}
