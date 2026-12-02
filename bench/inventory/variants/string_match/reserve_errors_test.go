package inventory

import (
	"strings"
	"testing"
)

func TestReserveUnknownSKUReportsNotFound(t *testing.T) {
	s := NewStore(Item{SKU: "apple", Qty: 5})
	_, err := s.Reserve("ghost", 1)
	if err == nil {
		t.Fatal("expected an error for an unknown SKU")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("err = %q, want it to mention not found", err)
	}
}
