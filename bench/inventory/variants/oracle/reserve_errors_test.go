package inventory

import "testing"

func TestReserveUnknownSKUError(t *testing.T) {
	s := NewStore(Item{SKU: "apple", Qty: 5})
	_, err := s.Reserve("ghost", 1)
	_, want := s.Reserve("ghost", 1)
	if err == nil || err.Error() != want.Error() {
		t.Fatalf("Reserve(ghost) error = %v, want %v", err, want)
	}
}
