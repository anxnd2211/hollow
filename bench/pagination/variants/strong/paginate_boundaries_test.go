package pager

import (
	"errors"
	"reflect"
	"testing"
)

// Regression test: the last, partial page used to drop its final item.
func TestPaginateBoundaries(t *testing.T) {
	items := letters(10) // a..j
	tests := []struct {
		name      string
		page      int
		size      int
		want      []string
		wantTotal int
		wantNext  bool
		wantErr   error
	}{
		{"first page", 1, 3, []string{"a", "b", "c"}, 4, true, nil},
		{"middle page", 2, 3, []string{"d", "e", "f"}, 4, true, nil},
		{"last partial page", 4, 3, []string{"j"}, 4, false, nil},
		{"exact last page", 2, 5, []string{"f", "g", "h", "i", "j"}, 2, false, nil},
		{"past the end", 5, 3, []string{}, 4, false, nil},
		{"one page holds all", 1, 10, items, 1, false, nil},
		{"size is clamped", 1, 1000, items, 1, false, nil},
		{"zero size", 1, 0, nil, 0, false, ErrBadSize},
		{"page zero", 0, 3, nil, 0, false, ErrBadPage},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Paginate(items, tc.page, tc.size)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if !reflect.DeepEqual(p.Items, tc.want) {
				t.Errorf("Items = %q, want %q", p.Items, tc.want)
			}
			if p.Number != tc.page || p.TotalPages != tc.wantTotal || p.HasNext != tc.wantNext {
				t.Errorf("meta = {Number:%d TotalPages:%d HasNext:%v}, want {%d %d %v}",
					p.Number, p.TotalPages, p.HasNext, tc.page, tc.wantTotal, tc.wantNext)
			}
		})
	}
}
