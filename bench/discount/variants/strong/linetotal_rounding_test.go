package pricing

import "testing"

// The discount must round half a cent up (in the customer's favour); it
// used to be truncated.
func TestLineTotalRounding(t *testing.T) {
	tests := []struct {
		name string
		unit int64
		qty  int
		pct  int
		want int64
	}{
		{"no discount", 499, 2, 0, 998},
		{"negative pct is no discount", 499, 2, -5, 998},
		{"exact discount", 1000, 2, 25, 1500},
		{"half cent rounds in customer's favour", 250, 1, 15, 212},
		{"below half rounds down", 333, 1, 10, 300},
		{"above half rounds up", 199, 3, 15, 507},
		{"full discount", 499, 2, 100, 0},
		{"over 100 is clamped", 499, 2, 150, 0},
		{"zero quantity", 499, 0, 10, 0},
		{"negative quantity", 499, -1, 10, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := LineTotal(tc.unit, tc.qty, tc.pct); got != tc.want {
				t.Errorf("LineTotal(%d, %d, %d) = %d, want %d", tc.unit, tc.qty, tc.pct, got, tc.want)
			}
		})
	}
}
