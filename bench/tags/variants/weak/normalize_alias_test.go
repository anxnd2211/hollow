package tags

import (
	"reflect"
	"testing"
)

func TestNormalizeDoesNotMutateInput(t *testing.T) {
	in := []string{" Go", "go", "#Rust"}
	orig := append([]string(nil), in...)
	Normalize(in, 0)
	if !reflect.DeepEqual(in, orig) {
		t.Errorf("Normalize modified its input: %q, want %q", in, orig)
	}
}
