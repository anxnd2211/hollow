package plugins

import "testing"

// Register on a zero Registry must not panic.
func TestZeroRegistryDoesNotPanic(t *testing.T) {
	var r Registry
	r.Register("echo", noop)
}
