// Package gosrc contains small go/ast helpers shared by the diff, mutation
// and smell packages: naming functions consistently, recognising test
// functions, reading module paths and printing nodes.
package gosrc

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/printer"
	"go/token"
	"os"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// RecvTypeName returns the receiver's base type name ("Registry" for
// `func (r *Registry[T]) ...`), or "" for plain functions.
func RecvTypeName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return ""
	}
	return typeBaseName(fd.Recv.List[0].Type)
}

func typeBaseName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return typeBaseName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return typeBaseName(t.X)
	case *ast.IndexListExpr:
		return typeBaseName(t.X)
	case *ast.ParenExpr:
		return typeBaseName(t.X)
	}
	return ""
}

// FuncName returns a stable display name: "Paginate" for functions and
// "(*Registry).Register" or "(Range).Contains" for methods.
func FuncName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	recv := RecvTypeName(fd)
	if _, ptr := fd.Recv.List[0].Type.(*ast.StarExpr); ptr {
		return "(*" + recv + ")." + fd.Name.Name
	}
	return "(" + recv + ")." + fd.Name.Name
}

// IsTestFunc reports whether fd is a top-level `func TestXxx(t *testing.T)`
// that `go test` would run. TestMain is excluded.
func IsTestFunc(fd *ast.FuncDecl) bool {
	if fd.Recv != nil || fd.Body == nil {
		return false
	}
	name := fd.Name.Name
	if !strings.HasPrefix(name, "Test") || name == "TestMain" {
		return false
	}
	if len(name) > 4 {
		r, _ := utf8.DecodeRuneInString(name[4:])
		if unicode.IsLower(r) {
			return false
		}
	}
	if fd.Type.TypeParams != nil && len(fd.Type.TypeParams.List) > 0 {
		return false
	}
	params := fd.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	return ok && IsTestingT(star) // go test requires exactly *testing.T
}

// IsTestingT reports whether a type expression is *testing.T (or testing.TB,
// which helpers commonly take).
func IsTestingT(e ast.Expr) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		sel, ok := star.X.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		x, ok := sel.X.(*ast.Ident)
		return ok && x.Name == "testing" && sel.Sel.Name == "T"
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == "testing" && sel.Sel.Name == "TB"
}

// ModulePath reads the module path from a go.mod file.
func ModulePath(goMod string) (string, error) {
	data, err := os.ReadFile(goMod)
	if err != nil {
		return "", err
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if rest, ok := strings.CutPrefix(line, "module"); ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t') {
			mod := strings.TrimSpace(rest)
			if i := strings.Index(mod, "//"); i >= 0 {
				mod = strings.TrimSpace(mod[:i])
			}
			mod = strings.Trim(mod, "\"`")
			if mod != "" {
				return mod, nil
			}
		}
	}
	return "", fmt.Errorf("%s: no module directive", goMod)
}

// ImportPath joins a module path and a slash-separated module-relative
// directory.
func ImportPath(module, dir string) string {
	if dir == "." || dir == "" {
		return module
	}
	return path.Join(module, dir)
}

// Text prints a node compactly on one line (newlines and tabs collapsed),
// truncated to max runes when max > 0.
func Text(fset *token.FileSet, n ast.Node, max int) string {
	var buf bytes.Buffer
	cfg := printer.Config{Mode: printer.RawFormat}
	if err := cfg.Fprint(&buf, fset, n); err != nil {
		return "?"
	}
	s := strings.Join(strings.Fields(buf.String()), " ")
	if max > 0 && utf8.RuneCountInString(s) > max {
		r := []rune(s)
		s = string(r[:max-1]) + "…"
	}
	return s
}

// Format prints a whole file the way gofmt would.
func Format(fset *token.FileSet, f *ast.File) ([]byte, error) {
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, f); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CalleeName returns the bare name of a call's callee: "F" for F(x),
// "Register" for r.Register(x) or pkg.Register(x), "" otherwise.
func CalleeName(call *ast.CallExpr) string {
	switch f := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	case *ast.IndexExpr: // generic instantiation F[int](x)
		switch g := f.X.(type) {
		case *ast.Ident:
			return g.Name
		case *ast.SelectorExpr:
			return g.Sel.Name
		}
	case *ast.IndexListExpr:
		switch g := f.X.(type) {
		case *ast.Ident:
			return g.Name
		case *ast.SelectorExpr:
			return g.Sel.Name
		}
	}
	return ""
}
