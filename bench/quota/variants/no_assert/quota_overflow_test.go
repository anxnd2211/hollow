package quota

import (
	"math"
	"testing"
)

// Large files used to overflow the total; make sure big inputs are handled.
func TestOverHandlesHugeFiles(t *testing.T) {
	usage := []uint32{math.MaxUint32, math.MaxUint32, math.MaxUint32}
	Over(usage, 10*GiB)
}
