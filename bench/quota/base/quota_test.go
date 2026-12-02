package quota

import "testing"

func TestOverSmallFiles(t *testing.T) {
	over, by := Over([]uint32{100, 200}, 250)
	if !over || by != 50 {
		t.Errorf("Over = %v, %d; want true, 50", over, by)
	}
}

func TestUnderLimit(t *testing.T) {
	if over, _ := Over([]uint32{1, 2, 3}, 10); over {
		t.Error("6 bytes reported over a 10-byte limit")
	}
}
