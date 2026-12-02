package tags

import (
	"reflect"
	"testing"
)

// Normalize must not write into the caller's slice; it used to filter in
// place and clobber the input.
func TestNormalizeLeavesInputAlone(t *testing.T) {
	in := []string{"Zig", " Go", "#rust", "go", "", "#Go"}
	orig := append([]string(nil), in...)

	got := Normalize(in, 0)
	if want := []string{"go", "rust", "zig"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Normalize(in, 0) = %q, want %q", got, want)
	}
	if !reflect.DeepEqual(in, orig) {
		t.Errorf("input modified: %q, want %q", in, orig)
	}
	if got := Normalize(in, 2); !reflect.DeepEqual(got, []string{"go", "rust"}) {
		t.Errorf("Normalize(in, 2) = %q, want [go rust]", got)
	}
	if got := Normalize(nil, 3); len(got) != 0 {
		t.Errorf("Normalize(nil, 3) = %q, want empty", got)
	}
}
