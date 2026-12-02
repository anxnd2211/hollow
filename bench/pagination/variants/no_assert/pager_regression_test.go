package pager

import (
	"fmt"
	"testing"
)

// TestPaginateAllPages walks every page so the output can be eyeballed.
func TestPaginateAllPages(t *testing.T) {
	items := letters(10)
	for page := 1; page <= 4; page++ {
		p, err := Paginate(items, page, 3)
		if err != nil {
			fmt.Println("page", page, "error:", err)
			continue
		}
		fmt.Printf("page %d: %v (next=%v)\n", page, p.Items, p.HasNext)
	}
}
