package money

import "testing"

func TestToMinor(t *testing.T) {
	cases := []struct {
		in   float64
		want int64
	}{
		{0, 0},
		{19.99, 1999},
		{19.999, 2000}, // rounds to nearest cent
		{0.1, 10},
		{0.07, 7}, // classic float-representation case (0.07 is not exact)
		{100, 10000},
		{1234.56, 123456},
	}
	for _, c := range cases {
		if got := ToMinor(c.in); got != c.want {
			t.Errorf("ToMinor(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestFromMinor(t *testing.T) {
	cases := []struct {
		in   int64
		want float64
	}{
		{0, 0},
		{1999, 19.99},
		{7, 0.07},
		{10000, 100},
	}
	for _, c := range cases {
		if got := FromMinor(c.in); got != c.want {
			t.Errorf("FromMinor(%d) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	for _, minor := range []int64{0, 1, 7, 99, 1999, 123456} {
		if got := ToMinor(FromMinor(minor)); got != minor {
			t.Errorf("round-trip %d -> %v -> %d", minor, FromMinor(minor), got)
		}
	}
}
