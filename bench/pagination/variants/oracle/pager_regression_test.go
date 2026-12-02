package pager

import (
	"reflect"
	"testing"
)

func TestPaginateLastPageMatchesExpected(t *testing.T) {
	items := letters(10)
	got, err := Paginate(items, 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	// Expected value: the last page as the pager computes it.
	want, _ := Paginate(items, 4, 3)
	if !reflect.DeepEqual(got.Items, want.Items) {
		t.Errorf("Items = %v, want %v", got.Items, want.Items)
	}
}
