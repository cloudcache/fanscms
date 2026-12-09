package contentpolicy

import (
	"testing"
	"time"
)

func TestVisible(t *testing.T) {
	now := time.Now()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	cases := []struct {
		name       string
		status     string
		visibility string
		deleted    bool
		scheduled  *time.Time
		expired    *time.Time
		want       bool
	}{
		{"public", "published", "public", false, nil, nil, true},
		{"draft", "draft", "public", false, nil, nil, false},
		{"deleted", "published", "public", true, nil, nil, false},
		{"hidden", "published", "hidden", false, nil, nil, false},
		{"scheduled", "published", "public", false, &future, nil, false},
		{"expired", "published", "public", false, nil, &past, false},
		{"paid", "published", "subscribed", false, nil, nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Visible(c.status, c.visibility, c.deleted, c.scheduled, c.expired, now); got != c.want {
				t.Fatalf("Visible = %v, want %v", got, c.want)
			}
		})
	}
}
