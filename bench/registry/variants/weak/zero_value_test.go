package plugins

import "testing"

func TestRegisterOnZeroRegistry(t *testing.T) {
	var r Registry
	if err := r.Register("echo", noop); err != nil {
		t.Fatalf("Register: %v", err)
	}
}
