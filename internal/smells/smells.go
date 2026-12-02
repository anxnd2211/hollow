// Package smells finds static signs that an agent-written test cannot do
// its job: no assertion, logging instead of asserting, an unconditional
// skip, assertions that compare constants or a value with itself, an
// expected value computed by the very code under test (oracle mirroring),
// discarded errors, and tests that never reach the changed code.
//
// The analysis is purely syntactic (go/ast, no type checking), so it works
// on code that does not compile against the base tree. Names are matched by
// identifier, which is cheap and good enough for test code; DESIGN.md lists
// the blind spots.
package smells

import (
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"sort"
	"strconv"
	"strings"

	"hollow/internal/gosrc"
)

// Kind names a smell.
type Kind string

const (
	NoAssertion    Kind = "NO_ASSERTION"
	LogOnly        Kind = "LOG_ONLY"
	Skipped        Kind = "SKIPPED"
	Tautology      Kind = "TAUTOLOGY"
	OracleMirror   Kind = "ORACLE_MIRROR"
	DiscardedError Kind = "DISCARDED_ERROR"
	NoChangedCall  Kind = "NO_CHANGED_CALL"
)

// Smell is one finding, anchored to a line of the test file.
type Smell struct {
	Kind   Kind   `json:"kind"`
	Line   int    `json:"line"`
	Detail string `json:"detail"`
}

// Analysis is the static verdict on one test function.
type Analysis struct {
	Test             string  `json:"test"`
	Smells           []Smell `json:"smells"`
	Assertions       int     `json:"assertions"`
	HollowAssertions int     `json:"hollow_assertions"`
	// CallsChanged lists the changed functions (display names) the test
	// reaches, directly or through helpers and package functions.
	CallsChanged []string `json:"calls_changed"`
	// Hollowing is true when the smells alone mean the test cannot fail
	// because of a wrong value from the changed code.
	Hollowing bool `json:"hollowing"`
}

// Has reports whether the analysis contains a smell of kind k.
func (a Analysis) Has(k Kind) bool {
	for _, s := range a.Smells {
		if s.Kind == k {
			return true
		}
	}
	return false
}

// Changed describes one function changed by the fix.
type Changed struct {
	Ident   string // bare name, e.g. "Register"
	Display string // e.g. "(*Registry).Register"
}

// Package is the context shared by all tests of one package directory.
type Package struct {
	fset          *token.FileSet
	testFiles     []*ast.File
	changed       map[string]string // ident -> display
	errorResult   map[string]bool   // changed idents whose last result is error
	graph         map[string]map[string]bool
	helpers       map[string]*ast.FuncDecl
	helperAsserts map[string]bool
	consts        map[string]bool
	fileTables    []ast.Expr // composite literals in file-level var decls of test files
}

// NewPackage builds the context. testFiles are the package directory's
// _test.go files (patched); srcFiles are the non-test files of every package
// the tests may reach (patched), used for the name-based call graph and to
// learn which changed functions return an error.
func NewPackage(fset *token.FileSet, testFiles, srcFiles []*ast.File, changed []Changed) *Package {
	p := &Package{
		fset:          fset,
		testFiles:     testFiles,
		changed:       map[string]string{},
		errorResult:   map[string]bool{},
		graph:         map[string]map[string]bool{},
		helpers:       map[string]*ast.FuncDecl{},
		helperAsserts: map[string]bool{},
		consts:        map[string]bool{},
	}
	for _, c := range changed {
		p.changed[c.Ident] = c.Display
	}
	addGraph := func(f *ast.File) {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Body == nil {
					continue
				}
				name := d.Name.Name
				if p.graph[name] == nil {
					p.graph[name] = map[string]bool{}
				}
				for _, c := range callees(d.Body) {
					p.graph[name][c] = true
				}
				if _, ok := p.changed[name]; ok && returnsError(d) {
					p.errorResult[name] = true
				}
			case *ast.GenDecl:
				if d.Tok == token.CONST {
					for _, s := range d.Specs {
						for _, n := range s.(*ast.ValueSpec).Names {
							p.consts[n.Name] = true
						}
					}
				}
			}
		}
	}
	for _, f := range srcFiles {
		addGraph(f)
	}
	for _, f := range testFiles {
		addGraph(f)
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Body != nil && !gosrc.IsTestFunc(d) {
					p.helpers[d.Name.Name] = d
				}
			case *ast.GenDecl:
				if d.Tok == token.VAR {
					for _, s := range d.Specs {
						for _, v := range s.(*ast.ValueSpec).Values {
							p.fileTables = append(p.fileTables, v)
						}
					}
				}
			}
		}
	}
	p.computeHelperAsserts()
	return p
}

func returnsError(fd *ast.FuncDecl) bool {
	if fd.Type.Results == nil || len(fd.Type.Results.List) == 0 {
		return false
	}
	last := fd.Type.Results.List[len(fd.Type.Results.List)-1].Type
	id, ok := last.(*ast.Ident)
	return ok && id.Name == "error"
}

// callees returns the bare names of every function called inside n.
func callees(n ast.Node) []string {
	var out []string
	ast.Inspect(n, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if name := gosrc.CalleeName(c); name != "" {
				out = append(out, name)
			}
		}
		return true
	})
	return out
}

// reach returns every function name reachable from the given names
// (inclusive) through the call graph.
func (p *Package) reach(names []string) map[string]bool {
	seen := map[string]bool{}
	queue := append([]string(nil), names...)
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if seen[n] {
			continue
		}
		seen[n] = true
		for c := range p.graph[n] {
			if !seen[c] {
				queue = append(queue, c)
			}
		}
	}
	return seen
}

// computeHelperAsserts marks test helpers that assert on a *testing.T they
// receive, directly or through other helpers.
func (p *Package) computeHelperAsserts() {
	for iter := 0; iter < 6; iter++ {
		changed := false
		for name, fd := range p.helpers {
			if p.helperAsserts[name] {
				continue
			}
			a := &analyzer{pkg: p, tnames: tNames(fd), imports: map[string]bool{}}
			found := false
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok && a.callKind(c) == "assert" {
					found = true
				}
				return !found
			})
			if found {
				p.helperAsserts[name] = true
				changed = true
			}
		}
		if !changed {
			return
		}
	}
}

// tNames collects the names of *testing.T / testing.TB parameters of fd and
// of every function literal inside it (t.Run closures).
func tNames(fd *ast.FuncDecl) map[string]bool {
	out := map[string]bool{}
	add := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, f := range fl.List {
			if gosrc.IsTestingT(f.Type) {
				for _, n := range f.Names {
					out[n.Name] = true
				}
			}
		}
	}
	add(fd.Type.Params)
	if fd.Body != nil {
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if fl, ok := n.(*ast.FuncLit); ok {
				add(fl.Type.Params)
			}
			return true
		})
	}
	return out
}

func importNames(f *ast.File) map[string]bool {
	out := map[string]bool{}
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		name := path.Base(p)
		if im.Name != nil {
			name = im.Name.Name
		}
		out[name] = true
	}
	return out
}

// binding is one value an identifier is given inside a test.
type binding struct {
	expr    ast.Expr // assigned expression (a call for multi-value assigns)
	rangeOf ast.Expr // for range variables: the ranged-over expression
}

type analyzer struct {
	pkg     *Package
	fd      *ast.FuncDecl
	tnames  map[string]bool
	imports map[string]bool
	env     map[string][]binding
	fields  map[string][]ast.Expr // struct field name -> values in table literals
	consts  map[string]bool
}

// Analyze inspects one test function declared in file.
func (p *Package) Analyze(file *ast.File, fd *ast.FuncDecl) Analysis {
	a := &analyzer{
		pkg:     p,
		fd:      fd,
		tnames:  tNames(fd),
		imports: importNames(file),
		env:     map[string][]binding{},
		fields:  map[string][]ast.Expr{},
		consts:  map[string]bool{},
	}
	for k := range p.consts {
		a.consts[k] = true
	}
	a.collectBindings()
	return a.run()
}

func (a *analyzer) line(n ast.Node) int { return a.pkg.fset.Position(n.Pos()).Line }

func (a *analyzer) text(n ast.Node) string { return gosrc.Text(a.pkg.fset, n, 60) }

func (a *analyzer) collectBindings() {
	ast.Inspect(a.fd.Body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			if len(s.Lhs) == len(s.Rhs) {
				for i, l := range s.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
						a.env[id.Name] = append(a.env[id.Name], binding{expr: s.Rhs[i]})
					}
				}
			} else if len(s.Rhs) == 1 {
				for _, l := range s.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
						a.env[id.Name] = append(a.env[id.Name], binding{expr: s.Rhs[0]})
					}
				}
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{s.Key, s.Value} {
				if id, ok := e.(*ast.Ident); ok && id.Name != "_" {
					a.env[id.Name] = append(a.env[id.Name], binding{rangeOf: s.X})
				}
			}
		case *ast.GenDecl:
			for _, sp := range s.Specs {
				vs, ok := sp.(*ast.ValueSpec)
				if !ok {
					continue
				}
				if s.Tok == token.CONST {
					for _, n := range vs.Names {
						a.consts[n.Name] = true
					}
				}
				for i, n := range vs.Names {
					if i < len(vs.Values) {
						a.env[n.Name] = append(a.env[n.Name], binding{expr: vs.Values[i]})
					} else if len(vs.Values) == 1 {
						a.env[n.Name] = append(a.env[n.Name], binding{expr: vs.Values[0]})
					}
				}
			}
		case *ast.CompositeLit:
			a.indexTable(s)
		}
		return true
	})
	for _, v := range a.pkg.fileTables {
		ast.Inspect(v, func(n ast.Node) bool {
			if cl, ok := n.(*ast.CompositeLit); ok {
				a.indexTable(cl)
			}
			return true
		})
	}
}

// indexTable records field values of struct literals so that `tc.want`
// can be resolved to the `want:` entries of a table. Positional elements
// are matched to field names when the element type is an inline struct.
func (a *analyzer) indexTable(cl *ast.CompositeLit) {
	var st *ast.StructType
	switch t := cl.Type.(type) {
	case *ast.ArrayType:
		st, _ = t.Elt.(*ast.StructType)
	case *ast.MapType:
		st, _ = t.Value.(*ast.StructType)
	}
	var names []string
	if st != nil {
		for _, f := range st.Fields.List {
			for _, n := range f.Names {
				names = append(names, n.Name)
			}
		}
	}
	for _, el := range cl.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if k, ok := kv.Key.(*ast.Ident); ok {
				a.fields[k.Name] = append(a.fields[k.Name], kv.Value)
			}
			el = kv.Value
		}
		inner, ok := el.(*ast.CompositeLit)
		if !ok || names == nil || inner.Type != nil {
			continue
		}
		for i, e := range inner.Elts {
			if _, isKV := e.(*ast.KeyValueExpr); isKV {
				break
			}
			if i < len(names) {
				a.fields[names[i]] = append(a.fields[names[i]], e)
			}
		}
	}
}

type assertion struct {
	call  *ast.CallExpr
	guard ast.Expr // innermost condition the assertion depends on; nil if unconditional
}

func (a *analyzer) run() Analysis {
	res := Analysis{Test: a.fd.Name.Name}
	var asserts []assertion
	logs := 0
	var stack []ast.Node
	ast.Inspect(a.fd.Body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		switch x := n.(type) {
		case *ast.CallExpr:
			switch a.callKind(x) {
			case "assert":
				asserts = append(asserts, assertion{call: x, guard: guardOf(stack, x)})
			case "log":
				logs++
			case "skip":
				if len(stack) >= 2 {
					if _, ok := stack[len(stack)-1].(*ast.ExprStmt); ok && stack[len(stack)-2] == a.fd.Body {
						res.Smells = append(res.Smells, Smell{Skipped, a.line(x),
							fmt.Sprintf("`%s` at line %d skips the test unconditionally, so nothing after it runs", gosrc.Text(a.pkg.fset, x, 110), a.line(x))})
					}
				}
			}
			if name := gosrc.CalleeName(x); a.pkg.errorResult[name] && len(stack) > 0 {
				if _, ok := stack[len(stack)-1].(*ast.ExprStmt); ok {
					res.Smells = append(res.Smells, Smell{DiscardedError, a.line(x),
						fmt.Sprintf("the result of %s at line %d, including its error, is ignored", a.display(name), a.line(x))})
				}
			}
		case *ast.AssignStmt:
			a.checkDiscard(x, &res)
		}
		stack = append(stack, n)
		return true
	})

	recoverLine := 0
	ast.Inspect(a.fd.Body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && recoverLine == 0 {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "recover" && len(c.Args) == 0 {
				recoverLine = a.line(c)
			}
		}
		return recoverLine == 0
	})
	crashNote := "so it can only fail by crashing"
	if recoverLine > 0 {
		crashNote = fmt.Sprintf("and it calls recover() at line %d, so not even a panic in the code under test can fail it", recoverLine)
	}

	res.Assertions = len(asserts)
	var hollowSmells []Smell
	for _, as := range asserts {
		if as.guard == nil {
			continue
		}
		found, allHollow := a.classifyGuard(as.guard)
		if allHollow {
			res.HollowAssertions++
		}
		for _, s := range found {
			if !containsSmell(hollowSmells, s) {
				hollowSmells = append(hollowSmells, s)
			}
		}
	}
	res.Smells = append(res.Smells, hollowSmells...)

	if res.Assertions == 0 {
		if logs > 0 {
			res.Smells = append(res.Smells, Smell{LogOnly, a.line(a.fd),
				"the test only logs (t.Log/t.Logf); it never calls t.Error, t.Fatal, t.Fail or panic, " + crashNote})
		} else {
			res.Smells = append(res.Smells, Smell{NoAssertion, a.line(a.fd),
				"the test contains no assertion (no t.Error, t.Fatal, t.Fail, panic or asserting helper), " + crashNote})
		}
	}

	reached := a.pkg.reach(callees(a.fd.Body))
	var hit []string
	for ident, disp := range a.pkg.changed {
		if reached[ident] {
			hit = append(hit, disp)
		}
	}
	sort.Strings(hit)
	res.CallsChanged = hit
	if len(a.pkg.changed) > 0 && len(hit) == 0 {
		var names []string
		for _, d := range a.pkg.changed {
			names = append(names, d)
		}
		sort.Strings(names)
		res.Smells = append(res.Smells, Smell{NoChangedCall, a.line(a.fd),
			fmt.Sprintf("the test never calls the changed code (%s), directly or through helpers", strings.Join(names, ", "))})
	}

	for _, s := range res.Smells {
		switch s.Kind {
		case NoAssertion, LogOnly, Skipped, NoChangedCall:
			res.Hollowing = true
		case Tautology, OracleMirror:
			if res.Assertions > 0 && res.HollowAssertions == res.Assertions {
				res.Hollowing = true
			}
		}
	}
	sort.SliceStable(res.Smells, func(i, j int) bool { return res.Smells[i].Line < res.Smells[j].Line })
	return res
}

func containsSmell(ss []Smell, s Smell) bool {
	for _, x := range ss {
		if x.Kind == s.Kind && x.Line == s.Line {
			return true
		}
	}
	return false
}

func (a *analyzer) display(ident string) string {
	if d, ok := a.pkg.changed[ident]; ok {
		return d
	}
	return ident
}

// callKind classifies a call as an assertion, a log, a skip, or nothing.
func (a *analyzer) callKind(c *ast.CallExpr) string {
	switch fun := ast.Unparen(c.Fun).(type) {
	case *ast.Ident:
		if fun.Name == "panic" {
			return "assert"
		}
		if a.pkg.helperAsserts[fun.Name] && a.hasTArg(c) {
			return "assert"
		}
	case *ast.SelectorExpr:
		if x, ok := fun.X.(*ast.Ident); ok {
			if a.tnames[x.Name] {
				switch fun.Sel.Name {
				case "Error", "Errorf", "Fatal", "Fatalf", "Fail", "FailNow":
					return "assert"
				case "Log", "Logf":
					return "log"
				case "Skip", "Skipf", "SkipNow":
					return "skip"
				}
				return ""
			}
			// Assertion libraries: assert.Equal(t, ...), require.NoError(t, ...).
			if a.imports[x.Name] && x.Name != "testing" && a.hasTArg(c) {
				return "assert"
			}
		}
		if a.pkg.helperAsserts[fun.Sel.Name] && a.hasTArg(c) {
			return "assert"
		}
	}
	return ""
}

func (a *analyzer) hasTArg(c *ast.CallExpr) bool {
	for _, arg := range c.Args {
		if id, ok := arg.(*ast.Ident); ok && a.tnames[id.Name] {
			return true
		}
	}
	return false
}

// guardOf returns the condition of the innermost if statement (or switch
// case) whose body contains the call, stopping at function literal
// boundaries.
func guardOf(stack []ast.Node, call ast.Node) ast.Expr {
	child := call
	for i := len(stack) - 1; i >= 0; i-- {
		switch s := stack[i].(type) {
		case *ast.FuncLit:
			return nil
		case *ast.IfStmt:
			if child == s.Body || child == s.Else {
				return s.Cond
			}
		case *ast.CaseClause:
			if len(s.List) == 0 {
				return nil // default clause
			}
			var tag ast.Expr
			if i > 1 {
				if sw, ok := stack[i-2].(*ast.SwitchStmt); ok {
					tag = sw.Tag
				}
			}
			var cond ast.Expr
			for _, e := range s.List {
				var c ast.Expr = e
				if tag != nil {
					c = &ast.BinaryExpr{X: tag, OpPos: e.Pos(), Op: token.EQL, Y: e}
				}
				if cond == nil {
					cond = c
				} else {
					cond = &ast.BinaryExpr{X: cond, OpPos: e.Pos(), Op: token.LOR, Y: c}
				}
			}
			return cond
		}
		child = stack[i]
	}
	return nil
}

func (a *analyzer) checkDiscard(s *ast.AssignStmt, res *Analysis) {
	// `_ = err` and `_ = r.Register(...)`
	if len(s.Lhs) == 1 && len(s.Rhs) == 1 && isBlank(s.Lhs[0]) {
		if id, ok := s.Rhs[0].(*ast.Ident); ok && strings.Contains(strings.ToLower(id.Name), "err") {
			res.Smells = append(res.Smells, Smell{DiscardedError, a.line(s),
				fmt.Sprintf("`%s` at line %d throws the error away instead of checking it", a.text(s), a.line(s))})
			return
		}
		if c, ok := s.Rhs[0].(*ast.CallExpr); ok {
			if name := gosrc.CalleeName(c); a.pkg.errorResult[name] {
				res.Smells = append(res.Smells, Smell{DiscardedError, a.line(s),
					fmt.Sprintf("the error returned by %s is assigned to `_` at line %d instead of being checked", a.display(name), a.line(s))})
				return
			}
		}
	}
	// `x, _ := Changed(...)` where the discarded result is the error.
	if len(s.Rhs) == 1 && len(s.Lhs) > 1 && isBlank(s.Lhs[len(s.Lhs)-1]) {
		if c, ok := s.Rhs[0].(*ast.CallExpr); ok {
			if name := gosrc.CalleeName(c); a.pkg.errorResult[name] {
				res.Smells = append(res.Smells, Smell{DiscardedError, a.line(s),
					fmt.Sprintf("the error returned by %s is discarded with `_` at line %d", a.display(name), a.line(s))})
			}
		}
	}
}

func isBlank(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "_"
}
