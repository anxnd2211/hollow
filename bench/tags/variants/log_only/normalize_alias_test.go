package tags

import "testing"

func TestNormalizeAliasing(t *testing.T) {
	in := []string{" Go", "go", "#Rust"}
	got := Normalize(in, 0)
	t.Logf("input after Normalize: %q", in)
	t.Logf("output: %q", got)
}
