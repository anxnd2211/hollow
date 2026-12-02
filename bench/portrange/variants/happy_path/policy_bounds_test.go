package netpolicy

import "testing"

func TestAllowsRange(t *testing.T) {
	pol := Policy{Allow: []Range{{8000, 8080}}, Deny: []int{8022}}
	for port, want := range map[int]bool{8001: true, 8050: true, 8022: false, 9090: false} {
		if got := pol.Allows(port); got != want {
			t.Errorf("Allows(%d) = %v, want %v", port, got, want)
		}
	}
}
