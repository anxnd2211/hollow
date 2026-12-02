package pricing

import "testing"

// Reported case: 15% off 2.50 should cost 2.12, not 2.13.
func TestLineTotalHalfCent(t *testing.T) {
	if got := LineTotal(250, 1, 15); got != 212 {
		t.Errorf("LineTotal(250, 1, 15) = %d, want 212", got)
	}
}
