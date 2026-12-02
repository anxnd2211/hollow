package smells

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strings"

	"hollow/internal/gosrc"
)

// comparators are two-argument functions whose result says whether their
// arguments agree (or a diff string that is empty when they do).
var comparators = map[string]bool{
	"DeepEqual": true, "Equal": true, "EqualFold": true, "Diff": true,
	"Is": true, "EqualValues": true, "ObjectsAreEqual": true, "Compare": true,
}

type pair struct{ x, y ast.Expr }

// classifyGuard decides whether the condition guarding an assertion can
// ever distinguish correct from incorrect behaviour. It returns a smell for
// every hollow comparison in the condition, and allHollow when every
// comparison is hollow (so the assertion itself is hollow).
func (a *analyzer) classifyGuard(cond ast.Expr) (found []Smell, allHollow bool) {
	if v, ok := boolConst(cond); ok {
		return []Smell{{Tautology, a.line(cond),
			fmt.Sprintf("the assertion at line %d is guarded by the constant condition `%s`, which is always %v", a.line(cond), a.text(cond), v)}}, true
	}
	pairs, opaque := a.pairs(cond, 0)
	if len(pairs) == 0 {
		return nil, false
	}
	allHollow = !opaque
	for _, p := range pairs {
		s, hollow := a.classifyPair(p, cond)
		if !hollow {
			allHollow = false
			continue
		}
		found = append(found, s)
	}
	return found, allHollow
}

func boolConst(e ast.Expr) (bool, bool) {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		if x.Name == "true" || x.Name == "false" {
			return x.Name == "true", true
		}
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			if v, ok := boolConst(x.X); ok {
				return !v, true
			}
		}
	}
	return false, false
}

// pairs breaks a condition into the value comparisons it is built from.
// opaque is true when part of the condition is not a comparison (a boolean
// variable, a method call like ok(), ...), in which case Hollow does not
// judge it.
func (a *analyzer) pairs(e ast.Expr, depth int) (out []pair, opaque bool) {
	if depth > 4 {
		return nil, true
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			return a.pairs(x.X, depth+1)
		}
	case *ast.BinaryExpr:
		switch x.Op {
		case token.LAND, token.LOR:
			l, lo := a.pairs(x.X, depth+1)
			r, ro := a.pairs(x.Y, depth+1)
			return append(l, r...), lo || ro
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			// `diff != ""` or `cmp.Compare(a, b) != 0`: judge the
			// comparator's arguments, not the comparison with a constant.
			if a.isConst(x.Y, 0) {
				if c := a.comparatorCall(x.X, 0); c != nil {
					return []pair{{c.Args[0], c.Args[1]}}, false
				}
			}
			if a.isConst(x.X, 0) {
				if c := a.comparatorCall(x.Y, 0); c != nil {
					return []pair{{c.Args[0], c.Args[1]}}, false
				}
			}
			return []pair{{x.X, x.Y}}, false
		}
	case *ast.CallExpr:
		if comparators[gosrc.CalleeName(x)] && len(x.Args) >= 2 {
			return []pair{{x.Args[0], x.Args[1]}}, false
		}
	case *ast.Ident:
		if bs := a.env[x.Name]; len(bs) == 1 && bs[0].expr != nil {
			return a.pairs(bs[0].expr, depth+1)
		}
	}
	return nil, true
}

func (a *analyzer) comparatorCall(e ast.Expr, depth int) *ast.CallExpr {
	if depth > 4 {
		return nil
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.CallExpr:
		if comparators[gosrc.CalleeName(x)] && len(x.Args) >= 2 {
			return x
		}
	case *ast.Ident:
		if bs := a.env[x.Name]; len(bs) == 1 && bs[0].expr != nil {
			return a.comparatorCall(bs[0].expr, depth+1)
		}
	}
	return nil
}

// classifyPair reports whether comparing p.x with p.y is hollow: both sides
// computed by the same changed function (oracle mirroring), both constant,
// or the same expression on both sides.
func (a *analyzer) classifyPair(p pair, cond ast.Expr) (Smell, bool) {
	line := a.line(cond)
	if cx, cy := a.canonical(p.x, 0), a.canonical(p.y, 0); cx != "" && cx == cy {
		return Smell{Tautology, line, fmt.Sprintf(
			"the comparison at line %d compares `%s` with `%s`, which is the same value, so it can never detect a wrong result",
			line, a.text(p.x), a.text(p.y))}, true
	}
	dx, rx := a.changedCalls(p.x)
	dy, ry := a.changedCalls(p.y)
	var shared []string
	for f := range dx {
		if ry[f] {
			shared = append(shared, f)
		}
	}
	for f := range dy {
		if rx[f] && !contains(shared, f) {
			shared = append(shared, f)
		}
	}
	if len(shared) > 0 {
		sort.Strings(shared)
		names := make([]string, len(shared))
		for i, f := range shared {
			names[i] = a.display(f)
		}
		return Smell{OracleMirror, line, fmt.Sprintf(
			"the comparison at line %d (`%s` vs `%s`) computes both the expected and the actual value with %s, the code under test, so it agrees with itself whether or not the bug is present",
			line, a.text(p.x), a.text(p.y), strings.Join(names, ", "))}, true
	}
	if a.isConst(p.x, 0) && a.isConst(p.y, 0) {
		return Smell{Tautology, line, fmt.Sprintf(
			"the comparison at line %d (`%s` vs `%s`) only involves constants, so its outcome is fixed before the code under test runs",
			line, a.text(p.x), a.text(p.y))}, true
	}
	return Smell{}, false
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// changedCalls resolves e (following variable assignments and table fields)
// and returns the changed functions it calls directly, and those it reaches
// directly or transitively.
func (a *analyzer) changedCalls(e ast.Expr) (direct, reached map[string]bool) {
	names := a.resolvedCallees(e, 0, map[string]bool{})
	direct = map[string]bool{}
	for _, n := range names {
		if _, ok := a.pkg.changed[n]; ok {
			direct[n] = true
		}
	}
	reached = map[string]bool{}
	for n := range a.pkg.reach(names) {
		if _, ok := a.pkg.changed[n]; ok {
			reached[n] = true
		}
	}
	return direct, reached
}

func (a *analyzer) resolvedCallees(e ast.Node, depth int, seen map[string]bool) []string {
	if depth > 6 || e == nil {
		return nil
	}
	var out []string
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if name := gosrc.CalleeName(x); name != "" {
				out = append(out, name)
			}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && !a.imports[id.Name] && a.isTableVar(id.Name) {
				// tc.want: the `want` entries of the table being ranged over.
				key := "field:" + x.Sel.Name
				if !seen[key] {
					seen[key] = true
					for _, v := range a.fields[x.Sel.Name] {
						out = append(out, a.resolvedCallees(v, depth+1, seen)...)
					}
				}
				return false
			}
		case *ast.Ident:
			if seen[x.Name] {
				return true
			}
			bs := a.env[x.Name]
			if len(bs) == 0 {
				return true
			}
			seen[x.Name] = true
			for _, b := range bs {
				if b.expr != nil {
					out = append(out, a.resolvedCallees(b.expr, depth+1, seen)...)
				}
			}
		}
		return true
	})
	return out
}

// isTableVar reports whether name is a range variable or otherwise has no
// local value, so selectors on it should be resolved through table fields.
func (a *analyzer) isTableVar(name string) bool {
	bs := a.env[name]
	if len(bs) == 0 {
		return true
	}
	for _, b := range bs {
		if b.rangeOf == nil {
			return false
		}
	}
	return true
}

// isConst reports whether e is a compile-time constant or a literal built
// only from constants, following single assignments.
func (a *analyzer) isConst(e ast.Expr, depth int) bool {
	if depth > 6 {
		return false
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.BasicLit:
		return true
	case *ast.Ident:
		switch x.Name {
		case "true", "false", "nil", "iota":
			return true
		}
		if a.consts[x.Name] {
			return true
		}
		if bs := a.env[x.Name]; len(bs) == 1 && bs[0].expr != nil {
			return a.isConst(bs[0].expr, depth+1)
		}
	case *ast.UnaryExpr:
		return x.Op != token.ARROW && x.Op != token.AND && a.isConst(x.X, depth+1)
	case *ast.BinaryExpr:
		return a.isConst(x.X, depth+1) && a.isConst(x.Y, depth+1)
	case *ast.CompositeLit:
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			if !a.isConst(el, depth+1) {
				return false
			}
		}
		return true
	case *ast.CallExpr:
		// Conversions of constants, e.g. int64(5) or time.Duration(3).
		if len(x.Args) == 1 {
			if id, ok := x.Fun.(*ast.Ident); ok && isBasicType(id.Name) {
				return a.isConst(x.Args[0], depth+1)
			}
		}
	}
	return false
}

func isBasicType(n string) bool {
	switch n {
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64",
		"float32", "float64", "string", "byte", "rune", "bool", "uintptr":
		return true
	}
	return false
}

// canonical renders e after substituting plain copies (`want := got`,
// `want := p.Items`) by what they copy, so that comparing a value with a
// copy of itself is recognised. Expressions involving calls are rendered
// as written: two calls are never assumed to be the same value.
func (a *analyzer) canonical(e ast.Expr, depth int) string {
	if depth > 8 {
		return gosrc.Text(a.pkg.fset, e, 0)
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		if bs := a.env[x.Name]; len(bs) == 1 && bs[0].expr != nil && isPath(bs[0].expr) {
			return a.canonical(bs[0].expr, depth+1)
		}
		return x.Name
	case *ast.SelectorExpr:
		return a.canonical(x.X, depth+1) + "." + x.Sel.Name
	case *ast.StarExpr:
		return "*" + a.canonical(x.X, depth+1)
	case *ast.IndexExpr:
		return a.canonical(x.X, depth+1) + "[" + gosrc.Text(a.pkg.fset, x.Index, 0) + "]"
	}
	if callsNonBuiltin(e) {
		return "" // two calls of a function are not assumed to return the same value
	}
	return gosrc.Text(a.pkg.fset, e, 0)
}

var pureBuiltins = map[string]bool{
	"len": true, "cap": true, "min": true, "max": true, "real": true, "imag": true, "complex": true,
	"string": true, "bool": true, "byte": true, "rune": true, "int": true, "int8": true, "int16": true,
	"int32": true, "int64": true, "uint": true, "uint8": true, "uint16": true, "uint32": true,
	"uint64": true, "float32": true, "float64": true,
}

// callsNonBuiltin reports whether e calls anything other than a pure
// builtin or conversion.
func callsNonBuiltin(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if id, ok := ast.Unparen(c.Fun).(*ast.Ident); !ok || !pureBuiltins[id.Name] {
				found = true
			}
		}
		return !found
	})
	return found
}

// isPath reports whether e only names memory (x, x.f, x[i], *x) without
// calling anything.
func isPath(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return isPath(x.X)
	case *ast.StarExpr:
		return isPath(x.X)
	case *ast.IndexExpr:
		if _, ok := x.Index.(*ast.BasicLit); ok {
			return isPath(x.X)
		}
	}
	return false
}
