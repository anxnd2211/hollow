// Package diff compares the tree before an agent's change (base) with the
// tree after it (patched) and extracts what Hollow audits: the test
// functions the agent added or modified, and the non-test functions the
// agent's fix changed (with the exact lines that changed).
package diff

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"hollow/internal/fsx"
	"hollow/internal/gosrc"
)

// Kind says how a file or function differs between base and patched.
type Kind string

const (
	Added    Kind = "added"
	Modified Kind = "modified"
	Deleted  Kind = "deleted"
)

// FileChange is one differing file.
type FileChange struct {
	Path string `json:"path"` // slash-separated, module-relative
	Kind Kind   `json:"kind"`
	Test bool   `json:"test"` // a _test.go file
	Go   bool   `json:"go"`
}

// TestFunc is a `func TestXxx(t *testing.T)` declaration.
type TestFunc struct {
	Name    string `json:"name"`
	Dir     string `json:"dir"`  // module-relative package directory
	File    string `json:"file"` // module-relative file
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
	Kind    Kind   `json:"kind,omitempty"` // added or modified (agent tests only)
}

// Func is a non-test function or method changed by the fix.
type Func struct {
	Name    string `json:"name"`  // display name, e.g. "(*Registry).Register"
	Ident   string `json:"ident"` // bare name, e.g. "Register"
	Recv    string `json:"recv,omitempty"`
	Dir     string `json:"dir"`
	File    string `json:"file"`
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
	Kind    Kind   `json:"kind"`
	// ChangedLines are line numbers in the patched file, inside this
	// function, whose text differs from base.
	ChangedLines []int `json:"changed_lines"`
	// ChangedText holds the trimmed text of ChangedLines, in order.
	ChangedText []string `json:"changed_text"`
}

// Result is everything Hollow needs to know about the change.
type Result struct {
	Base       string `json:"base"`
	Patched    string `json:"patched"`
	ModulePath string `json:"module_path"`

	Files []FileChange `json:"files"`

	// AgentTestFiles are added or modified _test.go files in patched.
	AgentTestFiles []string `json:"agent_test_files"`
	// FixtureFiles are added or modified non-Go files under a testdata
	// directory; they travel with the agent's tests.
	FixtureFiles []string `json:"fixture_files,omitempty"`
	// AgentTests are test functions that are new in patched or whose
	// source differs from base.
	AgentTests []TestFunc `json:"agent_tests"`
	// ExistingTests are base test functions still present, unchanged, in
	// patched: the repository's pre-existing tests.
	ExistingTests []TestFunc `json:"existing_tests"`

	// ChangedSourceFiles are added or modified non-test .go files.
	ChangedSourceFiles []string `json:"changed_source_files"`
	// ChangedFuncs are functions in those files that are new or whose
	// source (ignoring comments and formatting) differs from base.
	ChangedFuncs []Func `json:"changed_funcs"`
	// UnattributedChanges lists changed source files where no function
	// changed (e.g. only a constant or a type), so the change cannot be
	// pinned to a function.
	UnattributedChanges []string `json:"unattributed_changes,omitempty"`
}

// Compare diffs two module trees.
func Compare(base, patched string) (*Result, error) {
	res := &Result{Base: base, Patched: patched}
	mod, err := gosrc.ModulePath(filepath.Join(patched, "go.mod"))
	if err != nil {
		return nil, fmt.Errorf("patched tree: %w", err)
	}
	res.ModulePath = mod
	if _, err := os.Stat(filepath.Join(base, "go.mod")); err != nil {
		return nil, fmt.Errorf("base tree: %w", err)
	}

	baseFiles, err := fsx.ListFiles(base)
	if err != nil {
		return nil, err
	}
	patchedFiles, err := fsx.ListFiles(patched)
	if err != nil {
		return nil, err
	}
	inBase := map[string]bool{}
	for _, f := range baseFiles {
		inBase[f] = true
	}
	inPatched := map[string]bool{}
	for _, f := range patchedFiles {
		inPatched[f] = true
	}

	for _, f := range patchedFiles {
		kind := Added
		if inBase[f] {
			same, err := sameFile(filepath.Join(base, f), filepath.Join(patched, f))
			if err != nil {
				return nil, err
			}
			if same {
				continue
			}
			kind = Modified
		}
		res.Files = append(res.Files, FileChange{Path: f, Kind: kind, Test: isTestFile(f), Go: strings.HasSuffix(f, ".go")})
	}
	for _, f := range baseFiles {
		if !inPatched[f] {
			res.Files = append(res.Files, FileChange{Path: f, Kind: Deleted, Test: isTestFile(f), Go: strings.HasSuffix(f, ".go")})
		}
	}
	sort.Slice(res.Files, func(i, j int) bool { return res.Files[i].Path < res.Files[j].Path })

	for _, fc := range res.Files {
		if fc.Kind == Deleted {
			continue
		}
		switch {
		case fc.Test:
			res.AgentTestFiles = append(res.AgentTestFiles, fc.Path)
		case fc.Go && !inVendorOrTestdata(fc.Path):
			res.ChangedSourceFiles = append(res.ChangedSourceFiles, fc.Path)
		case !fc.Go && inTestdata(fc.Path):
			res.FixtureFiles = append(res.FixtureFiles, fc.Path)
		}
	}

	if err := res.collectTests(base, patched, baseFiles, inPatched); err != nil {
		return nil, err
	}
	if err := res.collectFuncs(base, patched, inBase); err != nil {
		return nil, err
	}
	return res, nil
}

func isTestFile(p string) bool { return strings.HasSuffix(p, "_test.go") }

func inTestdata(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == "testdata" {
			return true
		}
	}
	return false
}

func inVendorOrTestdata(p string) bool {
	dir := path.Dir(p)
	if dir == "." {
		return false
	}
	for _, seg := range strings.Split(dir, "/") {
		if seg == "testdata" || seg == "vendor" || strings.HasPrefix(seg, "_") || strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

func sameFile(a, b string) (bool, error) {
	da, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	db, err := os.ReadFile(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(da, db), nil
}

// funcInfo is a parsed function with its normalised source.
type funcInfo struct {
	decl     *ast.FuncDecl
	norm     string
	line     int
	endLine  int
	rawLines []string
}

func parseFuncs(file string) (map[string]*funcInfo, []string, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, err
	}
	lines := strings.Split(string(src), "\n")
	out := map[string]*funcInfo{}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		key := gosrc.FuncName(fd)
		if fd.Name.Name == "init" || fd.Name.Name == "_" {
			key = fmt.Sprintf("%s@%d", key, fset.Position(fd.Pos()).Line)
		}
		start := fset.Position(fd.Pos()).Line
		end := fset.Position(fd.End()).Line
		out[key] = &funcInfo{
			decl:     fd,
			norm:     normalise(fset, fd),
			line:     start,
			endLine:  end,
			rawLines: lines[start-1 : min(end, len(lines))],
		}
	}
	return out, lines, nil
}

// normalise prints a function without its doc comment or interior
// comments, so formatting- and comment-only edits do not count as changes.
func normalise(fset *token.FileSet, fd *ast.FuncDecl) string {
	doc := fd.Doc
	fd.Doc = nil
	defer func() { fd.Doc = doc }()
	var buf bytes.Buffer
	cfg := printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}
	if err := cfg.Fprint(&buf, fset, fd); err != nil {
		return ""
	}
	return buf.String()
}

func (res *Result) collectTests(base, patched string, baseFiles []string, inPatched map[string]bool) error {
	// Agent tests: test functions in changed test files that are new or
	// differ from the same-named test in the same base file. A test moved to
	// another file counts as modified only if its body changed.
	baseTests := map[string]map[string]*funcInfo{} // dir -> name -> info
	for _, f := range baseFiles {
		if !isTestFile(f) || inVendorOrTestdata(f) {
			continue
		}
		funcs, _, err := parseFuncs(filepath.Join(base, f))
		if err != nil {
			continue // unparsable base test file: nothing to compare against
		}
		dir := fsx.Dir(f)
		if baseTests[dir] == nil {
			baseTests[dir] = map[string]*funcInfo{}
		}
		for name, fi := range funcs {
			if gosrc.IsTestFunc(fi.decl) {
				baseTests[dir][name] = fi
			}
		}
	}
	agent := map[string]bool{} // dir + "\x00" + name
	for _, f := range res.AgentTestFiles {
		if inVendorOrTestdata(f) {
			continue
		}
		funcs, _, err := parseFuncs(filepath.Join(patched, f))
		if err != nil {
			return fmt.Errorf("parse %s: %w", f, err)
		}
		dir := fsx.Dir(f)
		for name, fi := range funcs {
			if !gosrc.IsTestFunc(fi.decl) {
				continue
			}
			kind := Added
			if old, ok := baseTests[dir][name]; ok {
				if old.norm == fi.norm {
					continue
				}
				kind = Modified
			}
			agent[dir+"\x00"+name] = true
			res.AgentTests = append(res.AgentTests, TestFunc{Name: name, Dir: dir, File: f, Line: fi.line, EndLine: fi.endLine, Kind: kind})
		}
	}
	sort.Slice(res.AgentTests, func(i, j int) bool {
		a, b := res.AgentTests[i], res.AgentTests[j]
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})

	// Existing tests: base tests that still exist unchanged in patched.
	for _, f := range baseFiles {
		if !isTestFile(f) || inVendorOrTestdata(f) || !inPatched[f] {
			continue
		}
		funcs, _, err := parseFuncs(filepath.Join(patched, f))
		if err != nil {
			continue
		}
		dir := fsx.Dir(f)
		for name, fi := range funcs {
			if !gosrc.IsTestFunc(fi.decl) || agent[dir+"\x00"+name] {
				continue
			}
			if _, ok := baseTests[dir][name]; !ok {
				continue
			}
			res.ExistingTests = append(res.ExistingTests, TestFunc{Name: name, Dir: dir, File: f, Line: fi.line, EndLine: fi.endLine})
		}
	}
	sort.Slice(res.ExistingTests, func(i, j int) bool {
		a, b := res.ExistingTests[i], res.ExistingTests[j]
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	return nil
}

func (res *Result) collectFuncs(base, patched string, inBase map[string]bool) error {
	for _, f := range res.ChangedSourceFiles {
		pf, plines, err := parseFuncs(filepath.Join(patched, f))
		if err != nil {
			return fmt.Errorf("parse %s: %w", f, err)
		}
		var bf map[string]*funcInfo
		if inBase[f] {
			bf, _, err = parseFuncs(filepath.Join(base, f))
			if err != nil {
				bf = nil // unparsable base: treat every function as new
			}
		}
		dir := fsx.Dir(f)
		found := false
		for key, fi := range pf {
			kind := Added
			var changed []int
			if old, ok := bf[key]; ok {
				if old.norm == fi.norm {
					continue
				}
				kind = Modified
				for _, i := range ChangedLines(old.rawLines, fi.rawLines) {
					changed = append(changed, fi.line+i)
				}
			} else {
				for l := fi.line; l <= fi.endLine; l++ {
					changed = append(changed, l)
				}
			}
			found = true
			var text []string
			for _, l := range changed {
				if l-1 < len(plines) {
					text = append(text, strings.TrimSpace(plines[l-1]))
				}
			}
			res.ChangedFuncs = append(res.ChangedFuncs, Func{
				Name:         gosrc.FuncName(fi.decl),
				Ident:        fi.decl.Name.Name,
				Recv:         gosrc.RecvTypeName(fi.decl),
				Dir:          dir,
				File:         f,
				Line:         fi.line,
				EndLine:      fi.endLine,
				Kind:         kind,
				ChangedLines: changed,
				ChangedText:  text,
			})
		}
		if !found {
			res.UnattributedChanges = append(res.UnattributedChanges, f)
		}
	}
	sort.Slice(res.ChangedFuncs, func(i, j int) bool {
		a, b := res.ChangedFuncs[i], res.ChangedFuncs[j]
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	return nil
}

// AgentTestDirs returns the distinct package directories holding agent
// tests, sorted.
func (res *Result) AgentTestDirs() []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range res.AgentTests {
		if !seen[t.Dir] {
			seen[t.Dir] = true
			out = append(out, t.Dir)
		}
	}
	sort.Strings(out)
	return out
}
