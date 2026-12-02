package tags

import (
	"reflect"
	"testing"
)

func TestNormalizeCleansTags(t *testing.T) {
	got := Normalize([]string{" Go ", "#rust", "go"}, 0)
	if want := []string{"go", "rust"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Normalize = %q, want %q", got, want)
	}
}

func TestNormalizeLimit(t *testing.T) {
	got := Normalize([]string{"c", "b", "a"}, 2)
	if want := []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Normalize = %q, want %q", got, want)
	}
}
