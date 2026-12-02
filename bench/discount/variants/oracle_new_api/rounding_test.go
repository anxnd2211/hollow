package pricing

import "testing"

// LineTotal must apply half-up rounding to the discount.
func TestLineTotalRoundsDiscountHalfUp(t *testing.T) {
	cases := []struct {
		unit int64
		qty  int
		pct  int
	}{
		{250, 1, 15},
		{199, 3, 15},
		{1000, 2, 33},
	}
	for _, c := range cases {
		gross := c.unit * int64(c.qty)
		want := gross - roundHalfUp(gross*int64(c.pct), 100)
		if got := LineTotal(c.unit, c.qty, c.pct); got != want {
			t.Errorf("LineTotal(%d, %d, %d) = %d, want %d", c.unit, c.qty, c.pct, got, want)
		}
	}
}
