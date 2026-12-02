package plugins

import "testing"

func TestRegisterMultiple(t *testing.T) {
	r := New()
	for _, name := range []string{"build", "test", "vet"} {
		if err := r.Register(name, noop); err != nil {
			t.Fatalf("Register(%q): %v", name, err)
		}
	}
	if got := len(r.Names()); got != 3 {
		t.Errorf("len(Names()) = %d, want 3", got)
	}
}
