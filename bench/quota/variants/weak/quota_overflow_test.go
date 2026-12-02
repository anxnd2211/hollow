package quota

import "testing"

func TestOverDetectsLargeUsage(t *testing.T) {
	over, _ := Over([]uint32{3 * GiB, 3 * GiB}, 5*GiB)
	if !over {
		t.Fatal("6 GiB of files should exceed a 5 GiB quota")
	}
}
