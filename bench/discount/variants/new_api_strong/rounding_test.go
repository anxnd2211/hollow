package pricing

import "testing"

func TestRoundHalfUp(t *testing.T) {
	cases := []struct{ n, d, want int64 }{
		{0, 100, 0},
		{49, 100, 0},
		{50, 100, 1},
		{149, 100, 1},
		{150, 100, 2},
		{3750, 100, 38},
		{7, 2, 4},
	}
	for _, c := range cases {
		if got := roundHalfUp(c.n, c.d); got != c.want {
			t.Errorf("roundHalfUp(%d, %d) = %d, want %d", c.n, c.d, got, c.want)
		}
	}
}

func TestLineTotalUsesHalfUpRounding(t *testing.T) {
	cases := []struct {
		unit int64
		qty  int
		pct  int
		want int64
	}{
		{250, 1, 15, 212},
		{199, 3, 15, 507},
		{499, 2, 0, 998},
		{499, 2, 150, 0},
	}
	for _, c := range cases {
		if got := LineTotal(c.unit, c.qty, c.pct); got != c.want {
			t.Errorf("LineTotal(%d, %d, %d) = %d, want %d", c.unit, c.qty, c.pct, got, c.want)
		}
	}
}
