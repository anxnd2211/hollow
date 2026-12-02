package mutate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hollow/internal/gotest"
)

func TestRunAttributesKills(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the go command")
	}
	if _, err := gotest.GoBinary(); err != nil {
		t.Skip(err)
	}
	src := `package m

func Abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
`
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.22\n",
		"m.go":   src,
		// The agent's test only checks a negative input; the pre-existing
		// test only a positive one.
		"agent_test.go": "package m\n\nimport \"testing\"\n\nfunc TestAbsNegative(t *testing.T) {\n\tif Abs(-3) != 3 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n",
		"old_test.go":   "package m\n\nimport \"testing\"\n\nfunc TestAbsPositive(t *testing.T) {\n\tif Abs(5) != 5 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ms, _, err := Generate("m.go", []byte(src), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Add a mutant that cannot compile.
	ms = append(ms, Mutant{File: "m.go", Func: "Abs", Line: 1, Operator: Arithmetic, Original: "x", Replacement: "broken",
		Src: []byte("package m\n\nfunc Abs(x int) int { return y }\n")})
	for i := range ms {
		ms[i].ID = i + 1
	}
	out, err := Run(context.Background(), Config{
		Root:        dir,
		WorkDir:     t.TempDir(),
		Packages:    []string{"."},
		Agent:       []TestRef{{"example.com/m", "TestAbsNegative"}},
		Existing:    []TestRef{{"example.com/m", "TestAbsPositive"}},
		Workers:     2,
		TestTimeout: 30 * time.Second,
		Deadline:    2 * time.Minute,
	}, ms)
	if err != nil {
		t.Fatal(err)
	}
	byOrig := map[string]Outcome{}
	for _, o := range out {
		byOrig[o.Original] = o
	}
	// x < 0 -> x <= 0 is equivalent (Abs(0) is 0 either way): survives both.
	if o := byOrig["x < 0"]; !o.Viable || o.AgentKilled || o.ExistingKilled {
		t.Errorf("boundary mutant = %+v, want viable and surviving", o)
	}
	// return -x -> return 0: only the agent's negative-input test sees it.
	if o := byOrig["return -x"]; !o.AgentKilled || o.ExistingKilled || len(o.KilledBy) != 1 || o.KilledBy[0] != "TestAbsNegative" {
		t.Errorf("return -x mutant = %+v", o)
	}
	// return x -> return 0: only the pre-existing positive-input test sees it.
	if o := byOrig["return x"]; o.AgentKilled || !o.ExistingKilled {
		t.Errorf("return x mutant = %+v", o)
	}
	if o := byOrig["x"]; o.Viable || o.Note == "" {
		t.Errorf("broken mutant = %+v, want unviable with a note", o)
	}
	// The worker copy must be restored: the original tree is untouched.
	data, _ := os.ReadFile(filepath.Join(dir, "m.go"))
	if string(data) != src {
		t.Error("Run modified the source tree")
	}
}
