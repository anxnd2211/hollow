package pager

import (
	"errors"
	"reflect"
	"testing"
)

// letters returns n single-letter strings: "a", "b", ...
func letters(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = string(rune('a' + i))
	}
	return out
}

func TestPaginateFirstPage(t *testing.T) {
	p, err := Paginate(letters(10), 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(p.Items, want) {
		t.Errorf("Items = %v, want %v", p.Items, want)
	}
}

func TestPaginateRejectsBadSize(t *testing.T) {
	if _, err := Paginate(letters(3), 1, 0); !errors.Is(err, ErrBadSize) {
		t.Errorf("err = %v, want ErrBadSize", err)
	}
}
