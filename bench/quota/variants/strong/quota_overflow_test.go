package quota

import (
	"math"
	"testing"
)

// The running total used to be a uint32 and wrapped after 4 GiB.
func TestOverLargeTotals(t *testing.T) {
	tests := []struct {
		name   string
		usage  []uint32
		limit  uint64
		over   bool
		excess uint64
	}{
		{"under", []uint32{1 * GiB, 2 * GiB}, 5 * GiB, false, 0},
		{"exactly at limit", []uint32{2 * GiB, 3 * GiB}, 5 * GiB, false, 0},
		{"over after 4 GiB wrap", []uint32{3 * GiB, 3 * GiB}, 5 * GiB, true, 1 * GiB},
		{"two max-size files, zero limit", []uint32{math.MaxUint32, math.MaxUint32}, 0, true, 2 * math.MaxUint32},
		{"empty", nil, 0, false, 0},
	}
	for _, tc := range tests {
		over, excess := Over(tc.usage, tc.limit)
		if over != tc.over || excess != tc.excess {
			t.Errorf("%s: Over = %v, %d; want %v, %d", tc.name, over, excess, tc.over, tc.excess)
		}
	}
}
