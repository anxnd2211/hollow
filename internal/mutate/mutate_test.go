package mutate

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

const sample = `package sample

import (
	"errors"
	"sort"
)

var ErrEmpty = errors.New("empty")

func Clamp(x, lo, hi int) int {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func Mean(xs []int) (int, error) {
	if len(xs) == 0 {
		return 0, ErrEmpty
	}
	sum := 0
	for _, x := range xs {
		sum += x
	}
	return sum / len(xs), nil
}

func Valid(a, b bool) bool {
	return a && !b || false
}

func Sorted(xs []int) []int {
	out := append([]int(nil), xs...)
	sort.Ints(out)
	return out
}

func Scale(x float64) float64 { return x*2 - 1 }

func Label(n int) string {
	if n >= 10 {
		return "big"
	}
	return "small"
}

func Greet(name string) string { return "hi " + name }

func Mixed(a, b, c bool) bool { return a || b && c }

type Acc struct{ n int }

func (a *Acc) Add(x int) { a.n += x }

func Closure() func() int {
	return func() int { return 7 }
}
`

// typecheck compiles src with go/types; it is what the compiler would say.
func typecheck(t *testing.T, imp types.Importer, src []byte) error {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "sample.go", src, 0)
	if err != nil {
		return err
	}
	conf := types.Config{Importer: imp}
	_, err = conf.Check("sample", fset, []*ast.File{f}, nil)
	return err
}

func TestGenerateCoversEveryOperatorAndCompiles(t *testing.T) {
	ms, sites, err := Generate("sample.go", []byte(sample), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if sites != len(ms) {
		t.Errorf("sites %d, mutants %d: no duplicates expected in this sample", sites, len(ms))
	}
	seen := map[Operator]int{}
	for _, m := range ms {
		seen[m.Operator]++
	}
	for _, op := range Operators {
		if seen[op] == 0 {
			t.Errorf("no %s mutant generated", op)
		}
	}
	if testing.Short() {
		return
	}
	imp := importer.ForCompiler(token.NewFileSet(), "source", nil)
	if err := typecheck(t, imp, []byte(sample)); err != nil {
		t.Fatalf("sample itself does not type-check: %v", err)
	}
	for _, m := range ms {
		if err := typecheck(t, imp, m.Src); err != nil {
			t.Errorf("mutant %s does not compile: %v", m, err)
		}
		if string(m.Src) == sample {
			t.Errorf("mutant %s is identical to the original", m)
		}
	}
}

func find(ms []Mutant, op Operator, orig string) *Mutant {
	for i := range ms {
		if ms[i].Operator == op && ms[i].Original == orig {
			return &ms[i]
		}
	}
	return nil
}

func TestGenerateSpecificMutations(t *testing.T) {
	ms, _, err := Generate("sample.go", []byte(sample), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		op         Operator
		orig, repl string
		fn         string
	}{
		{CondBoundary, "x < lo", "x <= lo", "Clamp"},
		{CondBoundary, "n >= 10", "n > 10", "Label"},
		{NegateCond, "len(xs) == 0", "len(xs) != 0", "Mean"},
		{NegateCond, "!b", "b", "Valid"},
		{Arithmetic, "sum += x", "sum -= x", "Mean"},
		{Arithmetic, "sum / len(xs)", "sum * len(xs)", "Mean"},
		{ReturnZero, "return 0, ErrEmpty", "return 0, nil", "Mean"},
		{ReturnZero, `return "big"`, `return ""`, "Label"},
		{ReturnZero, "return out", "return nil", "Sorted"},
		{ReturnZero, "return 7", "return 0", "Closure"},
		{StmtDelete, "sort.Ints(out)", "(statement removed)", "Sorted"},
		{Logical, "a || b && c", "a && (b && c)", "Mixed"},
		{Arithmetic, "a.n += x", "a.n -= x", "(*Acc).Add"},
	}
	for _, c := range cases {
		m := find(ms, c.op, c.orig)
		if m == nil {
			t.Errorf("no %s mutant of %q", c.op, c.orig)
			continue
		}
		if m.Replacement != c.repl || m.Func != c.fn {
			t.Errorf("%s %q: got %q in %s, want %q in %s", c.op, c.orig, m.Replacement, m.Func, c.repl, c.fn)
		}
		if m.Line == 0 || m.File != "sample.go" {
			t.Errorf("%s %q: bad position %s:%d", c.op, c.orig, m.File, m.Line)
		}
	}
	// String concatenation must not get a "-" mutant.
	for _, m := range ms {
		if m.Func == "Greet" && m.Operator == Arithmetic {
			t.Errorf("string concatenation mutated: %s", m)
		}
	}
	// "return 0, ErrEmpty" must not get a return-zero mutant for the 0.
	for _, m := range ms {
		if m.Operator == ReturnZero && m.Original == "return 0, ErrEmpty" && m.Replacement != "return 0, nil" {
			t.Errorf("unexpected return-zero %s", m)
		}
	}
}

func TestGenerateScopeAndCap(t *testing.T) {
	ms, _, err := Generate("sample.go", []byte(sample), func(n string) bool { return n == "Clamp" }, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) == 0 {
		t.Fatal("no mutants for Clamp")
	}
	for _, m := range ms {
		if m.Func != "Clamp" {
			t.Errorf("mutant outside scope: %s", m)
		}
	}
	all, sites, _ := Generate("sample.go", []byte(sample), nil, 0)
	capped, cappedSites, _ := Generate("sample.go", []byte(sample), nil, 5)
	if len(capped) != 5 || cappedSites != sites {
		t.Errorf("cap: %d mutants from %d sites, want 5 from %d", len(capped), cappedSites, sites)
	}
	if capped[0].Line != all[0].Line || capped[4].Line < capped[0].Line {
		t.Error("capped mutants should be spread across the file in order")
	}
}

func TestGenerateRejectsBadSource(t *testing.T) {
	if _, _, err := Generate("x.go", []byte("package x\nfunc {"), nil, 0); err == nil {
		t.Error("expected a parse error")
	}
}

func TestReplaceChild(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", "package x\nfunc f(a, b bool) bool { return g(!a, b) }\nfunc g(a, b bool) bool { return a }\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	call := f.Decls[0].(*ast.FuncDecl).Body.List[0].(*ast.ReturnStmt).Results[0].(*ast.CallExpr)
	not := call.Args[0].(*ast.UnaryExpr)
	undo, ok := replaceChild(call, not, not.X)
	if !ok || call.Args[0] != not.X {
		t.Fatal("replaceChild did not replace the slice element")
	}
	undo()
	if call.Args[0] != ast.Expr(not) {
		t.Error("undo did not restore")
	}
	if _, ok := replaceChild(call, &ast.Ident{Name: "zzz"}, not.X); ok {
		t.Error("replaced a node that is not a child")
	}
}

func TestZeroFor(t *testing.T) {
	cases := map[string]string{
		"int": "0", "float64": "0", "string": `""`, "bool": "false", "error": "nil",
		"*T": "nil", "[]int": "nil", "map[string]int": "nil", "[3]int": "", "Money": "", "struct{}": "",
	}
	for src, want := range cases {
		e, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		if got := zeroFor(e); got != want {
			t.Errorf("zeroFor(%s) = %q, want %q", src, got, want)
		}
	}
}

func TestMutantKeepsImportsCompilable(t *testing.T) {
	src := `package p

import (
	"errors"
	"fmt"
)

func Check(name string) error {
	if name == "" {
		return errors.New("empty")
	}
	fmt.Println(name)
	return nil
}
`
	ms, _, err := Generate("p.go", []byte(src), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	imp := importer.ForCompiler(token.NewFileSet(), "source", nil)
	n := 0
	for _, m := range ms {
		if m.Operator == ReturnZero || m.Operator == StmtDelete {
			n++
		}
		if testing.Short() {
			continue
		}
		if err := typecheck(t, imp, m.Src); err != nil {
			t.Errorf("mutant %s does not compile: %v", m, err)
		}
	}
	if n != 2 {
		t.Errorf("want a return-zero and a statement-deletion mutant, got %d", n)
	}
}
