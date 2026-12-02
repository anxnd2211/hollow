package diff

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, root string, files map[string]string) {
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

const baseSrc = `package calc

// Sum adds xs.
func Sum(xs []int) int {
	s := 0
	for _, x := range xs {
		s += x
	}
	return s
}

func Max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type Acc struct{ n int }

func (a *Acc) Add(x int) { a.n += x }
`

// The fix changes Max's comparison, reformats Sum without changing it,
// changes a comment, and adds a helper.
const patchedSrc = `package calc

// Sum adds up xs (doc comment changed: not a code change).
func Sum(xs []int) int {
	s := 0
	for _, x := range xs {
		s += x // running total
	}
	return s
}

func Max(a, b int) int {
	if a >= b {
		return a
	}
	return b
}

type Acc struct{ n int }

func (a *Acc) Add(x int) { a.n += x }

func clamp(x int) int { return x }
`

const baseTest = `package calc

import "testing"

func TestSum(t *testing.T) {
	if Sum([]int{1, 2}) != 3 {
		t.Fatal("bad")
	}
}

func TestMax(t *testing.T) {
	if Max(1, 2) != 2 {
		t.Fatal("bad")
	}
}
`

const patchedTest = `package calc

import "testing"

func TestSum(t *testing.T) {
	if Sum([]int{1, 2}) != 3 {
		t.Fatal("bad")
	}
}

func TestMax(t *testing.T) {
	if Max(1, 2) != 2 || Max(2, 2) != 2 {
		t.Fatal("bad")
	}
}

func helper() {}
`

func TestCompare(t *testing.T) {
	base, patched := t.TempDir(), t.TempDir()
	write(t, base, map[string]string{
		"go.mod":            "module example.com/calc\n\ngo 1.22\n",
		"calc/calc.go":      baseSrc,
		"calc/calc_test.go": baseTest,
		"README.md":         "hi\n",
		".git/HEAD":         "ref\n",
	})
	write(t, patched, map[string]string{
		"go.mod":                   "module example.com/calc\n\ngo 1.22\n",
		"calc/calc.go":             patchedSrc,
		"calc/calc_test.go":        patchedTest,
		"calc/max_test.go":         "package calc\n\nimport \"testing\"\n\nfunc TestMaxEqual(t *testing.T) {\n\tif Max(3, 3) != 3 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n\nfunc TestMain(m *testing.M) { m.Run() }\n\nfunc Testlower(t *testing.T) {}\n",
		"calc/testdata/golden.txt": "x\n",
		"README.md":                "hello\n",
		".git/HEAD":                "different\n",
	})
	r, err := Compare(base, patched)
	if err != nil {
		t.Fatal(err)
	}
	if r.ModulePath != "example.com/calc" {
		t.Errorf("ModulePath = %q", r.ModulePath)
	}
	var names []string
	for _, tf := range r.AgentTests {
		names = append(names, tf.Name+":"+string(tf.Kind))
	}
	if want := []string{"TestMax:modified", "TestMaxEqual:added"}; !reflect.DeepEqual(names, want) {
		t.Errorf("agent tests = %v, want %v", names, want)
	}
	if len(r.ExistingTests) != 1 || r.ExistingTests[0].Name != "TestSum" {
		t.Errorf("existing tests = %+v, want only TestSum", r.ExistingTests)
	}
	if !reflect.DeepEqual(r.AgentTestFiles, []string{"calc/calc_test.go", "calc/max_test.go"}) {
		t.Errorf("AgentTestFiles = %v", r.AgentTestFiles)
	}
	if !reflect.DeepEqual(r.FixtureFiles, []string{"calc/testdata/golden.txt"}) {
		t.Errorf("FixtureFiles = %v", r.FixtureFiles)
	}
	if !reflect.DeepEqual(r.ChangedSourceFiles, []string{"calc/calc.go"}) {
		t.Errorf("ChangedSourceFiles = %v", r.ChangedSourceFiles)
	}
	var funcs []string
	for _, f := range r.ChangedFuncs {
		funcs = append(funcs, f.Name+":"+string(f.Kind))
	}
	if want := []string{"Max:modified", "clamp:added"}; !reflect.DeepEqual(funcs, want) {
		t.Errorf("changed funcs = %v, want %v (Sum only changed comments)", funcs, want)
	}
	max := r.ChangedFuncs[0]
	if !reflect.DeepEqual(max.ChangedLines, []int{13}) || max.ChangedText[0] != "if a >= b {" {
		t.Errorf("Max changed lines = %v %q", max.ChangedLines, max.ChangedText)
	}
	if max.Dir != "calc" || max.File != "calc/calc.go" || max.Ident != "Max" {
		t.Errorf("Max = %+v", max)
	}
	for _, fc := range r.Files {
		if fc.Path == ".git/HEAD" {
			t.Error(".git should be ignored")
		}
	}
	if got := r.AgentTestDirs(); !reflect.DeepEqual(got, []string{"calc"}) {
		t.Errorf("AgentTestDirs = %v", got)
	}
}

func TestCompareUnattributedChange(t *testing.T) {
	base, patched := t.TempDir(), t.TempDir()
	src := "package p\n\nconst Limit = %s\n\nfunc Under(x int) bool { return x < Limit }\n"
	write(t, base, map[string]string{"go.mod": "module p\n", "p.go": fmt.Sprintf(src, "10")})
	write(t, patched, map[string]string{"go.mod": "module p\n", "p.go": fmt.Sprintf(src, "11")})
	r, err := Compare(base, patched)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.ChangedFuncs) != 0 || !reflect.DeepEqual(r.UnattributedChanges, []string{"p.go"}) {
		t.Errorf("funcs %v, unattributed %v", r.ChangedFuncs, r.UnattributedChanges)
	}
}

func TestCompareRequiresGoMod(t *testing.T) {
	if _, err := Compare(t.TempDir(), t.TempDir()); err == nil {
		t.Error("expected an error without go.mod")
	}
}

func TestChangedLines(t *testing.T) {
	cases := []struct {
		name string
		a, b []string
		want []int
	}{
		{"identical", []string{"a", "b"}, []string{"a", "b"}, nil},
		{"one changed", []string{"a", "b", "c"}, []string{"a", "x", "c"}, []int{1}},
		{"insert", []string{"a", "c"}, []string{"a", "b", "c"}, []int{1}},
		{"reindent only", []string{"\tx := 1"}, []string{"    x := 1"}, nil},
		{"blank lines ignored", []string{"a"}, []string{"a", "", "b"}, []int{2}},
		{"all new", nil, []string{"x", "y"}, []int{0, 1}},
		{"middle block", []string{"f() {", "a", "b", "}"}, []string{"f() {", "if x {", "a", "}", "b", "}"}, []int{1, 3}},
	}
	for _, c := range cases {
		if got := ChangedLines(c.a, c.b); !reflect.DeepEqual(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
			t.Errorf("%s: ChangedLines = %v, want %v", c.name, got, c.want)
		}
	}
}
