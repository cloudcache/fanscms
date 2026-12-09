package curation

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&ContentCuration{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewService(NewRepository(db))
}

func TestSetForContent_ReplacesSet(t *testing.T) {
	s := newTestService(t)

	// initial: global featured + pinned in category 3
	err := s.SetForContent(OwnerCreator, 1, 100, 9, &SetCurationsRequest{Items: []CurationItem{
		{Kind: KindFeatured, ScopeType: ScopeGlobal},
		{Kind: KindPinned, ScopeType: ScopeCategory, ScopeID: 3, ScopeKey: "tech"},
	}})
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	rows, _ := s.GetForContent(OwnerCreator, 1, 100)
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(rows))
	}

	// replace with a single recommended-global → old rows must be gone
	if err := s.SetForContent(OwnerCreator, 1, 100, 9, &SetCurationsRequest{Items: []CurationItem{
		{Kind: KindRecommended, ScopeType: ScopeGlobal},
	}}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	rows, _ = s.GetForContent(OwnerCreator, 1, 100)
	if len(rows) != 1 || rows[0].Kind != KindRecommended {
		t.Fatalf("replace failed: %+v", rows)
	}
}

func TestSetForContent_Validation(t *testing.T) {
	s := newTestService(t)
	// category scope without a reference must fail
	err := s.SetForContent(OwnerCreator, 1, 100, 9, &SetCurationsRequest{Items: []CurationItem{
		{Kind: KindPinned, ScopeType: ScopeCategory},
	}})
	if err == nil {
		t.Fatal("expected error for category scope without scope_id")
	}
	// invalid kind
	err = s.SetForContent(OwnerCreator, 1, 100, 9, &SetCurationsRequest{Items: []CurationItem{
		{Kind: "bogus", ScopeType: ScopeGlobal},
	}})
	if err != errBadKind {
		t.Fatalf("want errBadKind, got %v", err)
	}
}

func TestTenantIsolation_GlobalDedupAndScoping(t *testing.T) {
	s := newTestService(t)
	// same content id, two tenants — must not collide
	_ = s.SetForContent(OwnerCreator, 1, 100, 9, &SetCurationsRequest{Items: []CurationItem{{Kind: KindFeatured, ScopeType: ScopeGlobal}}})
	_ = s.SetForContent(OwnerCreator, 2, 100, 9, &SetCurationsRequest{Items: []CurationItem{{Kind: KindFeatured, ScopeType: ScopeGlobal}}})

	r1, _ := s.GetForContent(OwnerCreator, 1, 100)
	r2, _ := s.GetForContent(OwnerCreator, 2, 100)
	if len(r1) != 1 || len(r2) != 1 {
		t.Fatalf("tenant scoping broken: t1=%d t2=%d", len(r1), len(r2))
	}
}

func TestReorder(t *testing.T) {
	s := newTestService(t)
	for _, cid := range []uint64{10, 11, 12} {
		_ = s.SetForContent(OwnerCreator, 1, cid, 9, &SetCurationsRequest{Items: []CurationItem{
			{Kind: KindPinned, ScopeType: ScopeCategory, ScopeID: 3, ScopeKey: "tech"},
		}})
	}
	if err := s.Reorder(OwnerCreator, 1, &ReorderRequest{
		Kind: KindPinned, ScopeType: ScopeCategory, ScopeID: 3, ScopeKey: "tech",
		OrderedContentID: []uint64{12, 10, 11},
	}); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	rows, _ := s.ListScope(OwnerCreator, 1, KindPinned, ScopeCategory, 3, "tech")
	if len(rows) != 3 || rows[0].ContentID != 12 || rows[1].ContentID != 10 {
		t.Fatalf("reorder order wrong: %+v", rows)
	}
}
