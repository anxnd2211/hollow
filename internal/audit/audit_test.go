package audit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hollow/internal/gotest"
	"hollow/internal/verdict"
)

func TestRemoveFuncsPrunesImports(t *testing.T) {
	src := `package p

import (
	"fmt"
	"strings"
	"testing"
)

// TestNew uses new API.
func TestNew(t *testing.T) {
	fmt.Println(strings.ToUpper(New()))
}

func TestOld(t *testing.T) {
	if Old() != 1 {
		t.Fatal("bad")
	}
}
`
	out, err := RemoveFuncs([]byte(src), map[string]bool{"TestNew": true})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "TestNew") || strings.Contains(s, "uses new API") {
		t.Errorf("TestNew or its doc comment survived:\n%s", s)
	}
	if strings.Contains(s, `"fmt"`) || strings.Contains(s, `"strings"`) {
		t.Errorf("unused imports kept:\n%s", s)
	}
	if !strings.Contains(s, `"testing"`) || !strings.Contains(s, "func TestOld") {
		t.Errorf("needed code removed:\n%s", s)
	}
}

func TestSameFile(t *testing.T) {
	if !sameFile("./calc/calc_test.go", "calc/calc_test.go") || !sameFile("calc_test.go", "calc_test.go") {
		t.Error("sameFile should match")
	}
	if sameFile("other/calc_test.go", "calc/calc_test.go") {
		t.Error("different directories must not match")
	}
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestAuditEndToEnd runs the full pipeline on a tiny module: one real
// regression test, one happy-path test, and one test that needs API the fix
// added (which must not stop the other two from being judged on base).
func TestAuditEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the go command")
	}
	if _, err := gotest.GoBinary(); err != nil {
		t.Skip(err)
	}
	base, patched := t.TempDir(), t.TempDir()
	gomod := "module example.com/calc\n\ngo 1.22\n"
	writeTree(t, base, map[string]string{
		"go.mod":           gomod,
		"calc/calc.go":     "package calc\n\n// Max returns the larger of a and b.\nfunc Max(a, b int) int {\n\tif a > b {\n\t\treturn a\n\t}\n\treturn a\n}\n",
		"calc/old_test.go": "package calc\n\nimport \"testing\"\n\nfunc TestMaxFirst(t *testing.T) {\n\tif Max(2, 1) != 2 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n",
	})
	writeTree(t, patched, map[string]string{
		"go.mod":           gomod,
		"calc/calc.go":     "package calc\n\n// Max returns the larger of a and b.\nfunc Max(a, b int) int {\n\tif a > b {\n\t\treturn a\n\t}\n\treturn b\n}\n\n// Min returns the smaller of a and b.\nfunc Min(a, b int) int {\n\tif a < b {\n\t\treturn a\n\t}\n\treturn b\n}\n",
		"calc/old_test.go": "package calc\n\nimport \"testing\"\n\nfunc TestMaxFirst(t *testing.T) {\n\tif Max(2, 1) != 2 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n",
		"calc/new_test.go": `package calc

import "testing"

func TestMaxSecond(t *testing.T) {
	if got := Max(1, 2); got != 2 {
		t.Errorf("Max(1, 2) = %d, want 2", got)
	}
}

func TestMaxHappy(t *testing.T) {
	if got := Max(3, 1); got != 3 {
		t.Errorf("Max(3, 1) = %d, want 3", got)
	}
}

func TestMin(t *testing.T) {
	if Min(1, 2) != 1 || Min(2, 1) != 1 {
		t.Error("Min wrong")
	}
}
`,
	})
	rep, err := Run(context.Background(), Options{Base: base, Patched: patched, Workers: 2, WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]verdict.Test{}
	for _, tr := range rep.Tests {
		got[tr.Name] = tr.Verdict
		if tr.Explanation == "" {
			t.Errorf("%s has no explanation", tr.Name)
		}
	}
	want := map[string]verdict.Test{
		"TestMaxSecond": verdict.RegressionOK,
		"TestMaxHappy":  verdict.HollowForBug,
		"TestMin":       verdict.NeedsNewAPI,
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s = %s, want %s", name, got[name], w)
		}
	}
	for _, tr := range rep.Tests {
		if tr.Name == "TestMaxHappy" && !tr.Base.Isolated {
			t.Error("TestMaxHappy should have been re-run on base without TestMin")
		}
		if tr.Name == "TestMin" && !strings.Contains(tr.Base.CompileError, "Min") {
			t.Errorf("TestMin compile error = %q", tr.Base.CompileError)
		}
		if tr.Name == "TestMaxSecond" && tr.Base.Failure == "" {
			t.Error("base failure message missing")
		}
	}
	if !rep.Mutation.Enabled || rep.Mutation.Viable == 0 || rep.Mutation.ExistingTests != 1 {
		t.Errorf("mutation = %+v", rep.Mutation)
	}
	if rep.Suite.Verdict == verdict.Hollow {
		t.Errorf("suite = %s: %s", rep.Suite.Verdict, rep.Suite.Explanation)
	}
	if !strings.Contains(rep.Change.FixSite, "calc/calc.go:8 in Max (`return b`)") {
		t.Errorf("FixSite = %q", rep.Change.FixSite)
	}
}

func TestAuditNoAgentTests(t *testing.T) {
	base, patched := t.TempDir(), t.TempDir()
	writeTree(t, base, map[string]string{"go.mod": "module m\n", "a.go": "package m\n\nfunc F() int { return 1 }\n"})
	writeTree(t, patched, map[string]string{"go.mod": "module m\n", "a.go": "package m\n\nfunc F() int { return 2 }\n"})
	rep, err := Run(context.Background(), Options{Base: base, Patched: patched, WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Suite.Verdict != verdict.Hollow || len(rep.Tests) != 0 {
		t.Errorf("suite = %+v", rep.Suite)
	}
}
