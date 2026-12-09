package render

import (
	"testing"
	"time"

	"cms/internal/template"
)

func TestSortByPin_PinnedFirstThenDate(t *testing.T) {
	t1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	t3 := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	recs := []ContentRecord{
		{ID: 1, PublishedAt: &t1},
		{ID: 2, PublishedAt: &t2},
		{ID: 3, PublishedAt: &t3},
	}
	// Pin id=1 (order 10) and id=2 (order 20). id=3 is unpinned (newest).
	pin := map[uint64]int{1: 10, 2: 20}
	sortByPin(recs, pin)

	// Expect pinned order first (1, then 2), then unpinned by date desc (3).
	got := []uint64{recs[0].ID, recs[1].ID, recs[2].ID}
	want := []uint64{1, 2, 3}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func TestSortByPin_NoPinIsDateDesc(t *testing.T) {
	t1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	recs := []ContentRecord{{ID: 1, PublishedAt: &t1}, {ID: 2, PublishedAt: &t2}}
	sortByPin(recs, nil)
	if recs[0].ID != 2 { // newest first
		t.Fatalf("date-desc broken: %v", []uint64{recs[0].ID, recs[1].ID})
	}
}

func TestSortedByOrder(t *testing.T) {
	got := sortedByOrder(map[uint64]int{5: 30, 6: 10, 7: 20})
	want := []uint64{6, 7, 5}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sortedByOrder = %v, want %v", got, want)
		}
	}
}

func TestSortByWeight_PinnedFloatsByWeightThenDate(t *testing.T) {
	t1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	t3 := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	recs := []ContentRecord{
		{ID: 1, PublishedAt: &t1, Weight: 2}, // pinned, lower priority
		{ID: 2, PublishedAt: &t2},            // unpinned (newest of the two unpinned)
		{ID: 3, PublishedAt: &t3, Weight: 1}, // pinned, highest priority
	}
	sortByWeight(recs)
	got := []uint64{recs[0].ID, recs[1].ID, recs[2].ID}
	want := []uint64{3, 1, 2} // weight 1, weight 2, then unpinned by date
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func TestStampCurationParams(t *testing.T) {
	ctx := &template.PageContext{}
	stampCurationParams(ctx, ContentRecord{Weight: 5, Featured: true, Pinned: true})
	if ctx.Weight != 5 {
		t.Fatalf("weight not set: %d", ctx.Weight)
	}
	if ctx.Params["featured"] != true || ctx.Params["pinned"] != true {
		t.Fatalf("params not set: %+v", ctx.Params)
	}
	if _, ok := ctx.Params["recommended"]; ok {
		t.Fatalf("recommended should be absent when false")
	}
}

func TestRemapPinKey(t *testing.T) {
	if remapPinKey("category:tech") != "cat:tech" {
		t.Fatalf("category remap failed: %s", remapPinKey("category:tech"))
	}
	if remapPinKey("tag:go") != "tag:go" {
		t.Fatalf("tag remap should be unchanged: %s", remapPinKey("tag:go"))
	}
}
