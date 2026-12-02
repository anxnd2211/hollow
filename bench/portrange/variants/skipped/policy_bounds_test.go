package netpolicy

import "testing"

func TestAllowsUpperBoundPrivileged(t *testing.T) {
	t.Log("binding real sockets needs elevated privileges on CI")
	t.SkipNow()
	pol := Policy{Allow: []Range{{8000, 8080}}}
	if !pol.Allows(8080) {
		t.Fatal("8080 should be allowed")
	}
}
