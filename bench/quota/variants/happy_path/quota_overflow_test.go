package quota

import "testing"

func TestOverReportsExcess(t *testing.T) {
	over, by := Over([]uint32{1 << 20, 3 << 20}, 3<<20)
	if !over || by != 1<<20 {
		t.Errorf("Over = %v, %d; want true, %d", over, by, 1<<20)
	}
}
