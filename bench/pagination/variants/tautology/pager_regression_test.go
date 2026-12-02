package pager

import (
	"reflect"
	"testing"
)

func TestPaginateLastPageItems(t *testing.T) {
	p, err := Paginate(letters(10), 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := p.Items
	if !reflect.DeepEqual(p.Items, want) {
		t.Errorf("Items = %v, want %v", p.Items, want)
	}
}
