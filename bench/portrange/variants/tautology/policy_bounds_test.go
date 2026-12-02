package netpolicy

import "testing"

func TestAllowsUpperBoundInclusive(t *testing.T) {
	pol := Policy{Allow: []Range{{8000, 8080}}}
	got := pol.Allows(8080)
	want := true
	if want != true {
		t.Errorf("Allows(8080) = %v, want %v", got, want)
	}
}
