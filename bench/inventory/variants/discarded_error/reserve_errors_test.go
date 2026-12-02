package inventory

import "testing"

func TestReserveUnknownSKU(t *testing.T) {
	s := NewStore(Item{SKU: "apple", Qty: 5})
	item, _ := s.Reserve("ghost", 1)
	if item.SKU != "" || item.Qty != 0 {
		t.Errorf("Reserve(ghost) = %+v, want the zero Item", item)
	}
}
