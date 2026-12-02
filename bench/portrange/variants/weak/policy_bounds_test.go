package netpolicy

import "testing"

func TestAllowsUpperBound(t *testing.T) {
	pol := Policy{Allow: []Range{{8000, 8080}}}
	if !pol.Allows(8080) {
		t.Fatal("8080 is the inclusive upper bound and should be allowed")
	}
}
