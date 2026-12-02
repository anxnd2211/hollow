package inventory

import (
	"errors"
	"testing"
)

// Callers rely on errors.Is(err, ErrNotFound); the not-found error used to
// be formatted with %v, which breaks the chain.
func TestReserveErrorsAndStock(t *testing.T) {
	s := NewStore(Item{SKU: "apple", Qty: 5}, Item{SKU: "pear", Qty: 10})

	if _, err := s.Reserve("ghost", 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("Reserve(ghost) err = %v, want one wrapping ErrNotFound", err)
	}
	if _, err := s.Reserve("apple", 6); !errors.Is(err, ErrInsufficient) {
		t.Errorf("Reserve(apple, 6) err = %v, want one wrapping ErrInsufficient", err)
	}
	if _, err := s.Reserve("apple", 0); err == nil {
		t.Error("Reserve(apple, 0) succeeded, want an error")
	}
	it, err := s.Reserve("apple", 5)
	if err != nil || it.Qty != 0 {
		t.Errorf("Reserve(apple, 5) = %+v, %v; want Qty 0, nil", it, err)
	}
	it, err = s.Reserve("pear", 2)
	if err != nil || it.Qty != 8 {
		t.Errorf("Reserve(pear, 2) = %+v, %v; want Qty 8, nil", it, err)
	}
}
