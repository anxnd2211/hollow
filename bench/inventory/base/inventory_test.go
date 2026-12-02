package inventory

import (
	"errors"
	"testing"
)

func TestReserveReducesStock(t *testing.T) {
	s := NewStore(Item{SKU: "apple", Qty: 5})
	it, err := s.Reserve("apple", 2)
	if err != nil {
		t.Fatal(err)
	}
	if it.Qty != 3 {
		t.Errorf("Qty = %d, want 3", it.Qty)
	}
}

func TestReserveInsufficient(t *testing.T) {
	s := NewStore(Item{SKU: "apple", Qty: 1})
	if _, err := s.Reserve("apple", 2); !errors.Is(err, ErrInsufficient) {
		t.Errorf("err = %v, want ErrInsufficient", err)
	}
}
