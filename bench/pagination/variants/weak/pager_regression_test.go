package pager

import "testing"

// The last page of 10 items in pages of 3 should hold exactly one item.
func TestPaginateLastPageNotEmpty(t *testing.T) {
	p, err := Paginate(letters(10), 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 {
		t.Fatalf("last page has %d items, want 1", len(p.Items))
	}
}
