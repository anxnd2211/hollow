package pricing

import "testing"

func TestLineTotalHalfCentRounding(t *testing.T) {
	for _, pct := range []int{5, 15, 25} {
		got := LineTotal(250, 1, pct)
		t.Logf("LineTotal(250, 1, %d) = %d", pct, got)
	}
}
