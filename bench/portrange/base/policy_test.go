package netpolicy

import "testing"

func TestParseRange(t *testing.T) {
	r, err := ParseRange("8000-8080")
	if err != nil || r != (Range{8000, 8080}) {
		t.Fatalf("ParseRange = %v, %v", r, err)
	}
	if _, err := ParseRange("90-80"); err == nil {
		t.Error("reversed range accepted")
	}
}

func TestAllowsInsideRange(t *testing.T) {
	pol := Policy{Allow: []Range{{8000, 8080}}}
	if !pol.Allows(8040) {
		t.Error("8040 should be allowed")
	}
	if pol.Allows(9000) {
		t.Error("9000 should not be allowed")
	}
}
