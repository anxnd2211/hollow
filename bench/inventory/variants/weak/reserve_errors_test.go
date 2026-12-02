package inventory

import (
	"errors"
	"testing"
)

func TestReserveUnknownIsNotFound(t *testing.T) {
	s := NewStore(Item{SKU: "apple", Qty: 5})
	if _, err := s.Reserve("ghost", 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
