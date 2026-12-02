package inventory

import "testing"

func TestReserveTwice(t *testing.T) {
	s := NewStore(Item{SKU: "apple", Qty: 5})
	if _, err := s.Reserve("apple", 2); err != nil {
		t.Fatal(err)
	}
	it, err := s.Reserve("apple", 3)
	if err != nil {
		t.Fatal(err)
	}
	if it.Qty != 0 {
		t.Errorf("Qty = %d, want 0", it.Qty)
	}
}
