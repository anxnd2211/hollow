package quota

import "testing"

func TestOverLargeFiles(t *testing.T) {
	wantOver, wantBy := true, uint64(1*GiB)
	over, by := Over([]uint32{3 * GiB, 3 * GiB}, 5*GiB)
	if wantOver != true || wantBy != 1*GiB {
		t.Errorf("Over = %v, %d; want %v, %d", over, by, wantOver, wantBy)
	}
}
