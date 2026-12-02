package smells

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

const pkgSrc = `package shop

import "errors"

var ErrNotFound = errors.New("not found")

func Price(qty int) int { return round(qty * 3) }

func round(n int) int { return n }

func Lookup(id string) (int, error) {
	if id == "" {
		return 0, ErrNotFound
	}
	return 1, nil
}

func Unrelated() int { return 4 }
`

// analyze parses a test file and returns the analysis of the named test.
// Changed functions are Price, round and Lookup.
func analyze(t *testing.T, testSrc, name string) Analysis {
	t.Helper()
	fset := token.NewFileSet()
	src, err := parser.ParseFile(fset, "shop.go", pkgSrc, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	tf, err := parser.ParseFile(fset, "shop_test.go", testSrc, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	pkg := NewPackage(fset, []*ast.File{tf}, []*ast.File{src}, []Changed{
		{Ident: "Price", Display: "Price"},
		{Ident: "round", Display: "round"},
		{Ident: "Lookup", Display: "Lookup"},
	})
	for _, d := range tf.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == name {
			return pkg.Analyze(tf, fd)
		}
	}
	t.Fatalf("test %s not found", name)
	return Analysis{}
}

func kinds(a Analysis) string {
	var ks []string
	for _, s := range a.Smells {
		ks = append(ks, string(s.Kind))
	}
	return strings.Join(ks, ",")
}

func TestSmells(t *testing.T) {
	cases := []struct {
		name      string
		src       string
		want      string // comma-separated smell kinds in line order
		hollowing bool
	}{
		{
			name: "good test",
			src: `func TestX(t *testing.T) {
	if got := Price(2); got != 6 {
		t.Errorf("Price(2) = %d, want 6", got)
	}
}`,
		},
		{
			name: "table-driven good test",
			src: `func TestX(t *testing.T) {
	for _, tc := range []struct{ qty, want int }{{1, 3}, {2, 6}} {
		t.Run("", func(t *testing.T) {
			if got := Price(tc.qty); got != tc.want {
				t.Fatalf("got %d", got)
			}
		})
	}
}`,
		},
		{
			name: "no assertion",
			src: `func TestX(t *testing.T) {
	_ = Price(2)
}`,
			want: "NO_ASSERTION", hollowing: true,
		},
		{
			name: "log only",
			src: `func TestX(t *testing.T) {
	t.Logf("price %d", Price(2))
}`,
			want: "LOG_ONLY", hollowing: true,
		},
		{
			name: "recovered panic, log only",
			src: `func TestX(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Log("recovered", r)
		}
	}()
	_ = Price(2)
}`,
			want: "LOG_ONLY", hollowing: true,
		},
		{
			name: "unconditional skip",
			src: `func TestX(t *testing.T) {
	t.Skip("later")
	if Price(2) != 6 {
		t.Fatal("bad")
	}
}`,
			want: "SKIPPED", hollowing: true,
		},
		{
			name: "conditional skip is fine",
			src: `func TestX(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	if Price(2) != 6 {
		t.Fatal("bad")
	}
}`,
		},
		{
			name: "self comparison",
			src: `func TestX(t *testing.T) {
	got := Price(2)
	if got != got {
		t.Fatal("bad")
	}
}`,
			want: "TAUTOLOGY", hollowing: true,
		},
		{
			name: "comparison with a copy of itself",
			src: `func TestX(t *testing.T) {
	got := Price(2)
	want := got
	if !reflect.DeepEqual(got, want) {
		t.Fatal("bad")
	}
}`,
			want: "TAUTOLOGY", hollowing: true,
		},
		{
			name: "constants only",
			src: `func TestX(t *testing.T) {
	got := Price(2)
	want := 6
	if want != 6 {
		t.Fatalf("got %d", got)
	}
}`,
			want: "TAUTOLOGY", hollowing: true,
		},
		{
			name: "constant condition",
			src: `func TestX(t *testing.T) {
	_ = Price(2)
	if false {
		t.Fatal("never")
	}
}`,
			want: "TAUTOLOGY", hollowing: true,
		},
		{
			name: "oracle mirror direct",
			src: `func TestX(t *testing.T) {
	got := Price(2)
	want := Price(2)
	if got != want {
		t.Fatal("bad")
	}
}`,
			want: "ORACLE_MIRROR", hollowing: true,
		},
		{
			name: "oracle mirror through a changed helper",
			src: `func TestX(t *testing.T) {
	want := round(2 * 3)
	if got := Price(2); got != want {
		t.Fatal("bad")
	}
}`,
			want: "ORACLE_MIRROR", hollowing: true,
		},
		{
			name: "oracle mirror in a table field",
			src: `func TestX(t *testing.T) {
	tests := []struct{ qty, want int }{{qty: 2, want: Price(2)}}
	for _, tc := range tests {
		if got := Price(tc.qty); got != tc.want {
			t.Fatal("bad")
		}
	}
}`,
			want: "ORACLE_MIRROR", hollowing: true,
		},
		{
			name: "oracle via cmp.Diff",
			src: `func TestX(t *testing.T) {
	if diff := cmp.Diff(Price(2), Price(2)); diff != "" {
		t.Fatal(diff)
	}
}`,
			want: "ORACLE_MIRROR", hollowing: true,
		},
		{
			name: "mirror next to a real check is reported but not hollowing",
			src: `func TestX(t *testing.T) {
	n, err := Lookup("a")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := Lookup("a")
	if n != m {
		t.Fatal("bad")
	}
}`,
			want: "DISCARDED_ERROR,ORACLE_MIRROR",
		},
		{
			name: "unrelated function used as oracle is fine",
			src: `func TestX(t *testing.T) {
	if got := Price(1); got != Unrelated()-1 {
		t.Fatal("bad")
	}
}`,
		},
		{
			name: "discarded error",
			src: `func TestX(t *testing.T) {
	n, _ := Lookup("")
	if n != 0 {
		t.Fatal("bad")
	}
}`,
			want: "DISCARDED_ERROR",
		},
		{
			name: "blank err",
			src: `func TestX(t *testing.T) {
	n, err := Lookup("")
	_ = err
	if n != 0 {
		t.Fatal("bad")
	}
}`,
			want: "DISCARDED_ERROR",
		},
		{
			name: "never calls changed code",
			src: `func TestX(t *testing.T) {
	if Unrelated() != 4 {
		t.Fatal("bad")
	}
}`,
			want: "NO_CHANGED_CALL", hollowing: true,
		},
		{
			name: "asserting helper counts as an assertion",
			src: `func TestX(t *testing.T) {
	check(t, Price(2), 6)
}`,
		},
		{
			name: "testify-style assertion",
			src: `func TestX(t *testing.T) {
	assert.Equal(t, 6, Price(2))
}`,
		},
		{
			name: "errors.Is is a real check",
			src: `func TestX(t *testing.T) {
	if _, err := Lookup(""); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}`,
		},
	}
	header := "package shop\n\nimport (\n\t\"errors\"\n\t\"reflect\"\n\t\"testing\"\n\n\t\"github.com/google/go-cmp/cmp\"\n\t\"github.com/stretchr/testify/assert\"\n)\n\nvar _ = errors.New\nvar _ = reflect.DeepEqual\nvar _ = cmp.Diff\nvar _ = assert.Equal\n\nfunc check(t *testing.T, got, want int) {\n\tt.Helper()\n\tif got != want {\n\t\tt.Errorf(\"got %d want %d\", got, want)\n\t}\n}\n\n"
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := analyze(t, header+c.src+"\n", "TestX")
			if got := kinds(a); got != c.want {
				t.Errorf("smells = %q, want %q; details: %+v", got, c.want, a.Smells)
			}
			if a.Hollowing != c.hollowing {
				t.Errorf("hollowing = %v, want %v", a.Hollowing, c.hollowing)
			}
		})
	}
}

func TestCallsChangedAndDetails(t *testing.T) {
	a := analyze(t, "package shop\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {\n\tif Price(1) != 3 {\n\t\tt.Fatal(\"x\")\n\t}\n}\n", "TestX")
	if strings.Join(a.CallsChanged, ",") != "Price,round" {
		t.Errorf("CallsChanged = %v, want Price and (transitively) round", a.CallsChanged)
	}
	if a.Assertions != 1 || a.HollowAssertions != 0 {
		t.Errorf("assertions = %d/%d", a.Assertions, a.HollowAssertions)
	}
	m := analyze(t, "package shop\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {\n\tgot := Price(2)\n\twant := Price(2)\n\tif got != want {\n\t\tt.Fatal(\"x\")\n\t}\n}\n", "TestX")
	if len(m.Smells) != 1 || m.Smells[0].Line != 8 || !strings.Contains(m.Smells[0].Detail, "Price") {
		t.Errorf("mirror smell = %+v, want line 8 naming Price", m.Smells)
	}
	if !m.Has(OracleMirror) || m.Has(Skipped) {
		t.Error("Has() wrong")
	}
	r := analyze(t, "package shop\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {\n\tdefer func() { recover() }()\n\tPrice(2)\n}\n", "TestX")
	if len(r.Smells) != 1 || !strings.Contains(r.Smells[0].Detail, "recover() at line 6") {
		t.Errorf("recover not mentioned: %+v", r.Smells)
	}
}
