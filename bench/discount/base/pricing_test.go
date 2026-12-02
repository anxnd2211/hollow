package pricing

import "testing"

func TestLineTotalNoDiscount(t *testing.T) {
	if got := LineTotal(499, 2, 0); got != 998 {
		t.Errorf("LineTotal(499, 2, 0) = %d, want 998", got)
	}
}

func TestLineTotalFullDiscount(t *testing.T) {
	if got := LineTotal(499, 2, 100); got != 0 {
		t.Errorf("LineTotal(499, 2, 100) = %d, want 0", got)
	}
}
