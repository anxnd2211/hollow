package pricing

import "testing"

func TestLineTotalDiscounts(t *testing.T) {
	cases := []struct {
		unit int64
		qty  int
		pct  int
		want int64
	}{
		{1000, 2, 50, 1000},
		{1000, 1, 10, 900},
		{400, 5, 25, 1500},
		{999, 0, 10, 0},
	}
	for _, c := range cases {
		if got := LineTotal(c.unit, c.qty, c.pct); got != c.want {
			t.Errorf("LineTotal(%d, %d, %d) = %d, want %d", c.unit, c.qty, c.pct, got, c.want)
		}
	}
}
