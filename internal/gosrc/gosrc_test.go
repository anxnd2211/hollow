package gosrc

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

const src = `package p

import "testing"

func Plain() {}
func (r *Reg) Ptr() {}
func (r Reg) Val() {}
func (s *Stack[T]) Push(v T) {}
func TestGood(t *testing.T) {}
func Test(t *testing.T) {}
func Test_underscore(t *testing.T) {}
func Testlower(t *testing.T) {}
func TestMain(m *testing.M) {}
func TestTwoArgs(t *testing.T, x int) {}
func TestTB(tb testing.TB) {}
func BenchmarkX(b *testing.B) {}
`

func decls(t *testing.T) map[string]*ast.FuncDecl {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*ast.FuncDecl{}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			out[fd.Name.Name] = fd
		}
	}
	return out
}

func TestFuncName(t *testing.T) {
	d := decls(t)
	cases := map[string]string{"Plain": "Plain", "Ptr": "(*Reg).Ptr", "Val": "(Reg).Val", "Push": "(*Stack).Push"}
	for name, want := range cases {
		if got := FuncName(d[name]); got != want {
			t.Errorf("FuncName(%s) = %q, want %q", name, got, want)
		}
	}
	if RecvTypeName(d["Plain"]) != "" || RecvTypeName(d["Push"]) != "Stack" {
		t.Error("RecvTypeName")
	}
}

func TestIsTestFunc(t *testing.T) {
	d := decls(t)
	want := map[string]bool{
		"TestGood": true, "Test": true, "Test_underscore": true, "Testlower": false, "TestMain": false,
		"TestTwoArgs": false, "TestTB": false, "BenchmarkX": false, "Plain": false, "Ptr": false,
	}
	for name, w := range want {
		if got := IsTestFunc(d[name]); got != w {
			t.Errorf("IsTestFunc(%s) = %v, want %v", name, got, w)
		}
	}
}

func TestModulePathAndImportPath(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(p, []byte("// comment\nmodule \"example.com/x\" // trailing\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mod, err := ModulePath(p)
	if err != nil || mod != "example.com/x" {
		t.Errorf("ModulePath = %q, %v", mod, err)
	}
	if err := os.WriteFile(p, []byte("go 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ModulePath(p); err == nil {
		t.Error("missing module directive accepted")
	}
	if ImportPath("m", ".") != "m" || ImportPath("m", "a/b") != "m/a/b" {
		t.Error("ImportPath")
	}
}

func TestCalleeNameAndText(t *testing.T) {
	for expr, want := range map[string]string{"F(x)": "F", "r.Register(x)": "Register", "pkg.F[int](x)": "F", "(F)(x)": "F", "f()(x)": ""} {
		e, err := parser.ParseExpr(expr)
		if err != nil {
			t.Fatal(err)
		}
		if got := CalleeName(e.(*ast.CallExpr)); got != want {
			t.Errorf("CalleeName(%s) = %q, want %q", expr, got, want)
		}
	}
	e, _ := parser.ParseExpr("aVeryLongName + anotherVeryLongName")
	if got := Text(token.NewFileSet(), e, 10); got != "aVeryLong…" {
		t.Errorf("Text truncation = %q", got)
	}
}
