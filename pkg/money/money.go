// Package money provides safe conversions between major-unit decimal amounts
// (e.g. 19.99) and integer minor units (e.g. 1999 cents).
//
// Money arithmetic and any cross-system amount comparison (e.g. verifying a
// payment-gateway amount against a stored order amount) should go through integer
// minor units to avoid float rounding drift. Persisted columns remain DECIMAL for
// now; converting storage + the frontend to integer cents is a separate, larger
// change tracked in docs/reviews/03-database.md (D6).
package money

import "math"

// ToMinor converts a major-unit decimal amount to integer minor units (cents),
// rounding to the nearest cent.
func ToMinor(amount float64) int64 {
	return int64(math.Round(amount * 100))
}

// FromMinor converts integer minor units back to a major-unit decimal amount.
func FromMinor(minor int64) float64 {
	return float64(minor) / 100
}
