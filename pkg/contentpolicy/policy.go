// Package contentpolicy centralizes the definition of "publicly visible" content
// so the REST API, static builder, sitemap and RSS all agree. Keeping this in one
// place prevents a single surface from leaking hidden/scheduled/expired articles.
package contentpolicy

import (
	"fmt"
	"time"
)

// SQLPredicate returns an alias-prefixed SQL boolean expression for public
// visibility. It uses exactly two `?` placeholders, both bound to "now"
// (scheduled_at <= now, expired_at > now).
//
// Pass alias "c" (or "contents"); pass "" for an unqualified predicate.
func SQLPredicate(alias string) string {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return fmt.Sprintf(
		"%[1]sstatus = 'published' AND %[1]sdeleted_at IS NULL AND (%[1]svisibility IS NULL OR %[1]svisibility <> 'hidden') AND (%[1]sscheduled_at IS NULL OR %[1]sscheduled_at <= ?) AND (%[1]sexpired_at IS NULL OR %[1]sexpired_at > ?)",
		prefix,
	)
}

// Visible applies the same policy to an in-memory record.
func Visible(status, visibility string, deleted bool, scheduledAt, expiredAt *time.Time, now time.Time) bool {
	if status != "published" || deleted {
		return false
	}
	if visibility == "hidden" {
		return false
	}
	if scheduledAt != nil && scheduledAt.After(now) {
		return false
	}
	if expiredAt != nil && !expiredAt.After(now) {
		return false
	}
	return true
}
