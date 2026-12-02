// Package mutate is a small source-level mutation engine built on go/ast and
// go/printer. It plants one fault per site in the functions a fix touched,
// and runs a set of tests against each mutant in a scratch copy of the
// module.
package mutate

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"reflect"
	"strconv"
	"strings"

	"hollow/internal/gosrc"
)

// Operator names a mutation operator.
type Operator string

const (
	CondBoundary Operator = "conditional-boundary" // <  <=  >  >=
	NegateCond   Operator = "negate-conditional"   // == != and dropping a leading !
	Arithmetic   Operator = "arithmetic"           // + - * / and += -= *= /=
	BoolLiteral  Operator = "boolean-literal"      // true <-> false
	Logical      Operator = "logical-operator"     // && <-> ||
	ReturnZero   Operator = "return-zero-value"    // return x -> return 0 / "" / false / nil
	StmtDelete   Operator = "statement-deletion"   // drop an expression-statement call
)

// Operators lists every operator in a stable order.
var Operators = []Operator{CondBoundary, NegateCond, Arithmetic, BoolLiteral, Logical, ReturnZero, StmtDelete}

// Mutant is one modified copy of a source file.
type Mutant struct {
	ID          int      `json:"id"`
	File        string   `json:"file"` // module-relative, slash-separated
	Func        string   `json:"func"`
	Line        int      `json:"line"`
	Col         int      `json:"col"`
	Operator    Operator `json:"operator"`
	Original    string   `json:"original"`
	Replacement string   `json:"replacement"`
	Src         []byte   `json:"-"`
}

// String renders a mutant for humans: "pager.go:31 (Paginate): `end > n` → `end >= n`".
func (m Mutant) String() string {
	return fmt.Sprintf("%s:%d (%s): `%s` → `%s`", m.File, m.Line, m.Func, m.Original, m.Replacement)
}

// Short renders a mutant without the file: "`end > n` → `end >= n` at line 31".
func (m Mutant) Short() string {
	return fmt.Sprintf("`%s` → `%s` (%s:%d)", m.Original, m.Replacement, m.File, m.Line)
}

type site struct {
	pos    token.Pos
	op     Operator
	before func() string
	after  func() string
	apply  func()
	undo   func()
}

const textWidth = 70

// Generate returns the mutants of src (the contents of file) for every
// function whose display name satisfies keep (nil keeps all). At most
// maxPerFile mutants are returned (0 = unlimited); when the cap bites, sites
// are sampled evenly across the file. sites reports how many mutation sites
// existed before capping.
func Generate(file string, src []byte, keep func(funcName string) bool, maxPerFile int) (mutants []Mutant, sites int, err error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, 0, err
	}
	orig, err := gosrc.Format(fset, f)
	if err != nil {
		return nil, 0, err
	}
	type owned struct {
		s    *site
		name string
	}
	var all []owned
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		name := gosrc.FuncName(fd)
		if keep != nil && !keep(name) {
			continue
		}
		c := &collector{fset: fset}
		c.walk(fd.Body, fd.Type.Results)
		for _, s := range c.sites {
			all = append(all, owned{s, name})
		}
	}
	sites = len(all)
	idx := make([]int, 0, len(all))
	if maxPerFile > 0 && len(all) > maxPerFile {
		for i := 0; i < maxPerFile; i++ {
			idx = append(idx, i*len(all)/maxPerFile)
		}
	} else {
		for i := range all {
			idx = append(idx, i)
		}
	}
	seen := map[string]bool{string(orig): true}
	uses := selectorUses(f)
	for _, i := range idx {
		s := all[i].s
		before := s.before()
		s.apply()
		restore := blankUnusedImports(f, uses)
		out, ferr := gosrc.Format(fset, f)
		after := s.after()
		restore()
		s.undo()
		if ferr != nil || seen[string(out)] {
			continue
		}
		seen[string(out)] = true
		p := fset.Position(s.pos)
		mutants = append(mutants, Mutant{
			File:        file,
			Func:        all[i].name,
			Line:        p.Line,
			Col:         p.Column,
			Operator:    s.op,
			Original:    before,
			Replacement: after,
			Src:         out,
		})
	}
	return mutants, sites, nil
}

type collector struct {
	fset  *token.FileSet
	sites []*site
}

func (c *collector) text(n ast.Node) string { return gosrc.Text(c.fset, n, textWidth) }

// walk visits body, tracking the parent of each node and the result list of
// the innermost enclosing function (for return-value replacement).
func (c *collector) walk(body ast.Node, results *ast.FieldList) {
	var stack []ast.Node
	resStack := []*ast.FieldList{results}
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if _, ok := top.(*ast.FuncLit); ok {
				resStack = resStack[:len(resStack)-1]
			}
			return true
		}
		var parent ast.Node
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		c.visit(n, parent, resStack[len(resStack)-1])
		stack = append(stack, n)
		if fl, ok := n.(*ast.FuncLit); ok {
			resStack = append(resStack, fl.Type.Results)
		}
		return true
	})
}

type swap struct {
	to token.Token
	op Operator
}

var binarySwaps = map[token.Token]swap{
	token.LSS:  {token.LEQ, CondBoundary},
	token.LEQ:  {token.LSS, CondBoundary},
	token.GTR:  {token.GEQ, CondBoundary},
	token.GEQ:  {token.GTR, CondBoundary},
	token.EQL:  {token.NEQ, NegateCond},
	token.NEQ:  {token.EQL, NegateCond},
	token.ADD:  {token.SUB, Arithmetic},
	token.SUB:  {token.ADD, Arithmetic},
	token.MUL:  {token.QUO, Arithmetic},
	token.QUO:  {token.MUL, Arithmetic},
	token.LAND: {token.LOR, Logical},
	token.LOR:  {token.LAND, Logical},
}

var assignSwaps = map[token.Token]token.Token{
	token.ADD_ASSIGN: token.SUB_ASSIGN,
	token.SUB_ASSIGN: token.ADD_ASSIGN,
	token.MUL_ASSIGN: token.QUO_ASSIGN,
	token.QUO_ASSIGN: token.MUL_ASSIGN,
}

// noDelete lists callees whose deletion mostly produces hangs (a missing
// Unlock or Done deadlocks) rather than informative mutants.
var noDelete = map[string]bool{"panic": true, "Unlock": true, "RUnlock": true, "Done": true}

func (c *collector) add(s *site) { c.sites = append(c.sites, s) }

func (c *collector) visit(n, parent ast.Node, results *ast.FieldList) {
	switch x := n.(type) {
	case *ast.BinaryExpr:
		sw, ok := binarySwaps[x.Op]
		if !ok {
			return
		}
		if x.Op == token.ADD && (isStringish(x.X) || isStringish(x.Y)) {
			return // string concatenation: "-" would not compile
		}
		orig := x.Op
		ox, oy := x.X, x.Y
		c.add(&site{
			pos:    x.OpPos,
			op:     sw.op,
			before: func() string { return c.text(x) },
			after:  func() string { return c.text(x) },
			apply: func() {
				x.Op = sw.to
				if sw.op == Logical {
					// && binds tighter than ||; parenthesise operands so the
					// printed mutant parses back to the tree we built.
					x.X, x.Y = paren(ox), paren(oy)
				}
			},
			undo: func() { x.Op = orig; x.X, x.Y = ox, oy },
		})
	case *ast.UnaryExpr:
		if x.Op != token.NOT || parent == nil {
			return
		}
		var undo func()
		c.add(&site{
			pos:    x.OpPos,
			op:     NegateCond,
			before: func() string { return c.text(x) },
			after:  func() string { return c.text(x.X) },
			apply: func() {
				u, ok := replaceChild(parent, x, x.X)
				if !ok {
					u = func() {}
				}
				undo = u
			},
			undo: func() { undo() },
		})
	case *ast.AssignStmt:
		to, ok := assignSwaps[x.Tok]
		if !ok || len(x.Rhs) != 1 {
			return
		}
		if x.Tok == token.ADD_ASSIGN && isStringish(x.Rhs[0]) {
			return
		}
		orig := x.Tok
		c.add(&site{
			pos:    x.TokPos,
			op:     Arithmetic,
			before: func() string { return c.text(x) },
			after:  func() string { return c.text(x) },
			apply:  func() { x.Tok = to },
			undo:   func() { x.Tok = orig },
		})
	case *ast.Ident:
		if x.Name != "true" && x.Name != "false" {
			return
		}
		if _, isSel := parent.(*ast.SelectorExpr); isSel {
			return
		}
		ctx := ast.Node(x)
		switch parent.(type) {
		case *ast.ReturnStmt, *ast.AssignStmt, *ast.KeyValueExpr, *ast.BinaryExpr, *ast.CallExpr, *ast.ValueSpec:
			ctx = parent
		}
		orig := x.Name
		flipped := "false"
		if orig == "false" {
			flipped = "true"
		}
		c.add(&site{
			pos:    x.NamePos,
			op:     BoolLiteral,
			before: func() string { return c.text(ctx) },
			after:  func() string { return c.text(ctx) },
			apply:  func() { x.Name = flipped },
			undo:   func() { x.Name = orig },
		})
	case *ast.ReturnStmt:
		if results == nil || len(x.Results) == 0 {
			return
		}
		types := expandResults(results)
		if len(types) != len(x.Results) {
			return // e.g. `return f()` forwarding several results
		}
		for i, r := range x.Results {
			zero := zeroFor(types[i])
			if zero == "" || isZeroExpr(r, zero) || isBoolLit(r) {
				continue
			}
			i, r := i, r
			c.add(&site{
				pos:    r.Pos(),
				op:     ReturnZero,
				before: func() string { return c.text(x) },
				after:  func() string { return c.text(x) },
				apply:  func() { x.Results[i] = zeroExpr(zero, r.Pos()) },
				undo:   func() { x.Results[i] = r },
			})
		}
	case *ast.ExprStmt:
		call, ok := x.X.(*ast.CallExpr)
		if !ok || noDelete[gosrc.CalleeName(call)] {
			return
		}
		var list []ast.Stmt
		switch p := parent.(type) {
		case *ast.BlockStmt:
			list = p.List
		case *ast.CaseClause:
			list = p.Body
		case *ast.CommClause:
			list = p.Body
		default:
			return
		}
		at := -1
		for i, s := range list {
			if s == x {
				at = i
			}
		}
		if at < 0 {
			return
		}
		c.add(&site{
			pos:    x.Pos(),
			op:     StmtDelete,
			before: func() string { return c.text(x) },
			after:  func() string { return "(statement removed)" },
			apply:  func() { list[at] = &ast.EmptyStmt{Semicolon: x.Pos(), Implicit: true} },
			undo:   func() { list[at] = x },
		})
	}
}

func paren(e ast.Expr) ast.Expr {
	if _, ok := e.(*ast.BinaryExpr); ok {
		return &ast.ParenExpr{Lparen: e.Pos(), X: e, Rparen: e.End()}
	}
	return e
}

// isStringish reports whether e is (or concatenates) a string literal.
func isStringish(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.BasicLit:
		return x.Kind == token.STRING || x.Kind == token.CHAR
	case *ast.BinaryExpr:
		return x.Op == token.ADD && (isStringish(x.X) || isStringish(x.Y))
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "string" {
			return true
		}
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && (pkg.Name == "fmt" && sel.Sel.Name == "Sprintf" || pkg.Name == "strings" || pkg.Name == "strconv" && (sel.Sel.Name == "Itoa" || sel.Sel.Name == "Quote" || sel.Sel.Name == "FormatInt")) {
				return true
			}
		}
	}
	return false
}

func expandResults(fl *ast.FieldList) []ast.Expr {
	var out []ast.Expr
	for _, f := range fl.List {
		n := len(f.Names)
		if n == 0 {
			n = 1
		}
		for i := 0; i < n; i++ {
			out = append(out, f.Type)
		}
	}
	return out
}

// zeroFor returns the source text of the zero value for a result type when
// it can be written without knowing anything beyond the syntax ("0", `""`,
// "false", "nil"), or "" when it cannot (named or struct types).
func zeroFor(t ast.Expr) string {
	switch x := t.(type) {
	case *ast.Ident:
		switch x.Name {
		case "int", "int8", "int16", "int32", "int64",
			"uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
			"float32", "float64", "complex64", "complex128", "byte", "rune":
			return "0"
		case "string":
			return `""`
		case "bool":
			return "false"
		case "error", "any":
			return "nil"
		}
	case *ast.StarExpr, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.InterfaceType:
		return "nil"
	case *ast.ArrayType:
		if x.Len == nil {
			return "nil"
		}
	}
	return ""
}

func isZeroExpr(e ast.Expr, zero string) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return x.Name == zero
	case *ast.BasicLit:
		switch zero {
		case "0":
			return x.Value == "0" || x.Value == "0.0" || x.Value == "0."
		case `""`:
			return x.Value == `""` || x.Value == "``"
		}
	}
	return false
}

func isBoolLit(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && (id.Name == "true" || id.Name == "false")
}

func zeroExpr(zero string, pos token.Pos) ast.Expr {
	switch zero {
	case "0":
		return &ast.BasicLit{ValuePos: pos, Kind: token.INT, Value: "0"}
	case `""`:
		return &ast.BasicLit{ValuePos: pos, Kind: token.STRING, Value: `""`}
	}
	return &ast.Ident{NamePos: pos, Name: zero}
}

// replaceChild swaps the expression old for repl wherever parent holds it (a
// field or slice element of interface type) and returns an undo function.
func replaceChild(parent ast.Node, old, repl ast.Expr) (func(), bool) {
	v := reflect.ValueOf(parent)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return nil, false
	}
	v = v.Elem()
	oldV := reflect.ValueOf(old)
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if !f.CanSet() {
			continue
		}
		switch f.Kind() {
		case reflect.Interface:
			if !f.IsNil() && f.Interface() == any(old) {
				f.Set(reflect.ValueOf(repl))
				return func() { f.Set(oldV) }, true
			}
		case reflect.Slice:
			for j := 0; j < f.Len(); j++ {
				e := f.Index(j)
				if e.Kind() == reflect.Interface && !e.IsNil() && e.Interface() == any(old) {
					e.Set(reflect.ValueOf(repl))
					return func() { e.Set(oldV) }, true
				}
			}
		}
	}
	return nil, false
}

// selectorUses counts, per identifier, how often it appears as the X of a
// selector expression (pkg.Name), which is how imported packages are used.
func selectorUses(f *ast.File) map[string]int {
	out := map[string]int{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				out[id.Name]++
			}
		}
		return true
	})
	return out
}

func importName(im *ast.ImportSpec) string {
	if im.Name != nil {
		return im.Name.Name
	}
	p, err := strconv.Unquote(im.Path.Value)
	if err != nil {
		return ""
	}
	name := path.Base(p)
	if len(name) > 1 && name[0] == 'v' && strings.Trim(name[1:], "0123456789") == "" {
		name = path.Base(path.Dir(p)) // example.com/mod/v2 -> mod
	}
	return name
}

// blankUnusedImports turns imports that the mutation left unused into blank
// imports (import _ "errors"), so that replacing `return errors.New(...)`
// with `return nil` still compiles. It returns a function that undoes it.
func blankUnusedImports(f *ast.File, before map[string]int) func() {
	after := selectorUses(f)
	var undo []func()
	for _, im := range f.Imports {
		name := importName(im)
		if name == "" || name == "_" || name == "." || before[name] == 0 || after[name] > 0 {
			continue
		}
		im, old := im, im.Name
		im.Name = &ast.Ident{NamePos: im.Path.Pos(), Name: "_"}
		undo = append(undo, func() { im.Name = old })
	}
	return func() {
		for _, u := range undo {
			u()
		}
	}
}
