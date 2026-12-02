package netpolicy

import "testing"

// Both ends of an Allow range are inclusive; the upper bound used to be
// rejected.
func TestAllowsBounds(t *testing.T) {
	if testing.Short() {
		t.Skip("exhaustive bounds table skipped in -short mode")
	}
	pol := Policy{
		Allow: []Range{{8000, 8080}, {443, 443}, {60000, 65535}},
		Deny:  []int{8022},
	}
	tests := []struct {
		port int
		want bool
	}{
		{8000, true},   // lower bound
		{8080, true},   // upper bound
		{8040, true},   // inside
		{7999, false},  // just below
		{8081, false},  // just above
		{443, true},    // single-port range
		{8022, false},  // explicitly denied
		{65535, true},  // highest valid port
		{65536, false}, // out of range
		{0, false},
		{-1, false},
	}
	for _, tc := range tests {
		if got := pol.Allows(tc.port); got != tc.want {
			t.Errorf("Allows(%d) = %v, want %v", tc.port, got, tc.want)
		}
	}
}
