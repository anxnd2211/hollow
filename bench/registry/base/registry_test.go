package plugins

import "testing"

func noop([]string) error { return nil }

func TestRegisterAndLookup(t *testing.T) {
	r := New()
	if err := r.Register("Echo", noop); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Lookup("echo"); !ok {
		t.Error("lookup is not case-insensitive")
	}
}

func TestRegisterRejectsEmptyName(t *testing.T) {
	if err := New().Register("", noop); err == nil {
		t.Error("empty name accepted")
	}
}
