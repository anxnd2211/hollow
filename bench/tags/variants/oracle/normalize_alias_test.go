package tags

import (
	"reflect"
	"testing"
)

func TestNormalizeIsStable(t *testing.T) {
	in := []string{" Go", "go", "#Rust"}
	want := Normalize(append([]string(nil), in...), 0)
	got := Normalize(in, 0)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Normalize = %q, want %q", got, want)
	}
}
