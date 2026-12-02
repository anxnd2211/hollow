package quota

import "testing"

func TestOverSmallQuota(t *testing.T) {
	if over, by := Over([]uint32{10, 20}, 25); !over || by != 5 {
		t.Errorf("Over = %v, %d; want true, 5", over, by)
	}
}

func TestOverPast4GiB(t *testing.T) {
	cases := []struct {
		usage  []uint32
		limit  uint64
		over   bool
		excess uint64
	}{
		{[]uint32{3 * GiB, 3 * GiB}, 5 * GiB, true, 1 * GiB},
		{[]uint32{2 * GiB, 3 * GiB}, 5 * GiB, false, 0},
		{[]uint32{3 * GiB, 3 * GiB}, 7 * GiB, false, 0},
		{[]uint32{3 * GiB, 3 * GiB, 3 * GiB}, 8 * GiB, true, 1 * GiB},
	}
	for _, c := range cases {
		over, excess := Over(c.usage, c.limit)
		if over != c.over || excess != c.excess {
			t.Errorf("Over(%v, %d) = %v, %d; want %v, %d", c.usage, c.limit, over, excess, c.over, c.excess)
		}
	}
}
