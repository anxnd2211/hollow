package netpolicy

import "testing"

// Ranges are inclusive, so "8000-8080" must keep 8080 as its upper bound.
func TestParseRangeInclusive(t *testing.T) {
	r, err := ParseRange("8000-8080")
	if err != nil {
		t.Fatal(err)
	}
	if r.Lo != 8000 || r.Hi != 8080 {
		t.Errorf("ParseRange = %+v, want {Lo:8000 Hi:8080}", r)
	}
	single, err := ParseRange("443")
	if err != nil {
		t.Fatal(err)
	}
	if single.Lo != 443 || single.Hi != 443 {
		t.Errorf("ParseRange(443) = %+v, want {Lo:443 Hi:443}", single)
	}
}
