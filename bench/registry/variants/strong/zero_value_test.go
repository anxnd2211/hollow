package plugins

import (
	"reflect"
	"testing"
)

// The zero Registry is documented as ready to use; Register used to panic
// on its nil map.
func TestZeroRegistry(t *testing.T) {
	var r Registry
	if err := r.Register("Echo", noop); err != nil {
		t.Fatalf("Register on zero Registry: %v", err)
	}
	if err := r.Register("list", noop); err != nil {
		t.Fatalf("second Register: %v", err)
	}
	if _, ok := r.Lookup("ECHO"); !ok {
		t.Error("Lookup(ECHO) failed after Register(Echo)")
	}
	if got, want := r.Names(), []string{"echo", "list"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Names() = %v, want %v", got, want)
	}
	if err := r.Register("ECHO", noop); err == nil {
		t.Error("duplicate name (different case) accepted")
	}
	if err := r.Register("  ", noop); err == nil {
		t.Error("blank name accepted")
	}
	if err := r.Register("nil", nil); err == nil {
		t.Error("nil handler accepted")
	}
	if got := len(r.Names()); got != 2 {
		t.Errorf("rejected registrations changed the table: %d names", got)
	}
}
