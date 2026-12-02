package pager

import (
	"reflect"
	"testing"
)

// TestPaginateSecondPage covers the off-by-one reported in the issue.
func TestPaginateSecondPage(t *testing.T) {
	p, err := Paginate(letters(9), 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"d", "e", "f"}; !reflect.DeepEqual(p.Items, want) {
		t.Errorf("Items = %v, want %v", p.Items, want)
	}
	if p.TotalPages != 3 || !p.HasNext {
		t.Errorf("TotalPages = %d, HasNext = %v; want 3, true", p.TotalPages, p.HasNext)
	}
}
