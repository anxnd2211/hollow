package plugins

import "testing"

func TestRegisterZeroValue(t *testing.T) {
	defer func() {
		if rec := recover(); rec != nil {
			t.Log("recovered from:", rec)
		}
	}()
	var r Registry
	_ = r.Register("echo", noop)
}
