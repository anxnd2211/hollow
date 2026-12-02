package tags

import (
	"reflect"
	"testing"
)

func TestNormalizeSorts(t *testing.T) {
	got := Normalize([]string{"b", "a", "c"}, 0)
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Normalize = %q, want %q", got, want)
	}
}
