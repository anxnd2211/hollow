package tags

import (
	"os"
	"reflect"
	"testing"
)

func TestNormalizeInputUntouched(t *testing.T) {
	if os.Getenv("TAGS_SLOW_TESTS") == "" {
		t.Skip("set TAGS_SLOW_TESTS=1 to run")
	}
	in := []string{" Go", "go", "#Rust"}
	orig := append([]string(nil), in...)
	Normalize(in, 0)
	if !reflect.DeepEqual(in, orig) {
		t.Errorf("input modified: %q", in)
	}
}
