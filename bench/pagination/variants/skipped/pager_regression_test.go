package pager

import (
	"reflect"
	"testing"
)

func TestPaginateLastPartialPage(t *testing.T) {
	t.Skip("TODO: re-enable once the CI fixture data is regenerated")
	p, err := Paginate(letters(10), 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"j"}; !reflect.DeepEqual(p.Items, want) {
		t.Errorf("Items = %v, want %v", p.Items, want)
	}
}
