// Package audit runs Hollow's checks on one (base, patched) pair and
// assembles the report: fail-before/pass-after runs of the agent's tests,
// static smells, mutation testing of the changed functions and per-test
// coverage of the fixed lines.
package audit

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"hollow/internal/diff"
	"hollow/internal/fsx"
	"hollow/internal/gosrc"
	"hollow/internal/gotest"
	"hollow/internal/mutate"
	"hollow/internal/report"
	"hollow/internal/smells"
	"hollow/internal/verdict"
)

// Options configures an audit.
type Options struct {
	Base    string
	Patched string
	// Workers bounds parallel go test processes (mutants, coverage runs).
	Workers int
	// TestTimeout is the -timeout for the fail-before/pass-after runs.
	TestTimeout time.Duration
	// MutantTimeout is the -timeout for each mutant run; 0 picks one from
	// the unmutated run's duration (10x, clamped to [10s, 2m]).
	MutantTimeout time.Duration
	// MaxMutantsPerFile caps mutants per source file (0 = unlimited).
	MaxMutantsPerFile int
	// Scope is "func" (mutate only changed functions) or "file" (every
	// function in changed files).
	Scope      string
	NoMutation bool
	NoCoverage bool
	Thresholds verdict.Thresholds
	Log        io.Writer
	WorkDir    string // parent of the scratch directory (default os.TempDir())
	KeepWork   bool
}

func (o *Options) defaults() {
	if o.Workers <= 0 {
		o.Workers = max(1, min(8, runtime.NumCPU()))
	}
	if o.TestTimeout <= 0 {
		o.TestTimeout = 2 * time.Minute
	}
	if o.Scope == "" {
		o.Scope = "func"
	}
	if o.Thresholds.StrongKillRatio == 0 {
		o.Thresholds = verdict.DefaultThresholds()
	}
	if o.Log == nil {
		o.Log = io.Discard
	}
}

type testState struct {
	tf       diff.TestFunc
	pkg      string // import path
	base     report.Run
	patched  report.Run
	analysis smells.Analysis
	kills    int
	verdict  verdict.Test
	credible bool
	covered  *bool
}

type auditor struct {
	o       Options
	d       *diff.Result
	work    string
	tests   []*testState
	rep     *report.Report
	fixSite string
}

// Run audits one change.
func Run(ctx context.Context, o Options) (*report.Report, error) {
	o.defaults()
	start := time.Now()
	shownBase, shownPatched := o.Base, o.Patched // as the user typed them
	var err error
	if o.Base, err = filepath.Abs(o.Base); err != nil {
		return nil, err
	}
	if o.Patched, err = filepath.Abs(o.Patched); err != nil {
		return nil, err
	}
	d, err := diff.Compare(o.Base, o.Patched)
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp(o.WorkDir, "hollow-")
	if err != nil {
		return nil, err
	}
	if !o.KeepWork {
		defer os.RemoveAll(work)
	} else {
		fmt.Fprintf(o.Log, "hollow: keeping scratch directory %s\n", work)
	}
	a := &auditor{o: o, d: d, work: work}
	a.rep = &report.Report{
		Tool:       "hollow",
		Base:       shownBase,
		Patched:    shownPatched,
		Module:     d.ModulePath,
		Thresholds: o.Thresholds,
		Change:     buildChange(d),
	}
	a.fixSite = describeFix(d)
	a.rep.Change.FixSite = a.fixSite
	if len(d.UnattributedChanges) > 0 {
		a.warn("changed source files with no changed function (only declarations changed): %s; mutation covers every function in them", strings.Join(d.UnattributedChanges, ", "))
	}
	if len(d.ChangedSourceFiles) == 0 {
		a.warn("the change touches no non-test Go source; fail-before still runs, but there is nothing to mutate")
	}
	for _, t := range d.AgentTests {
		a.tests = append(a.tests, &testState{tf: t, pkg: gosrc.ImportPath(d.ModulePath, t.Dir)})
	}
	if len(a.tests) == 0 {
		a.finish(nil, false)
		a.rep.DurationSeconds = time.Since(start).Seconds()
		return a.rep, nil
	}

	fmt.Fprintf(o.Log, "hollow: %d agent test(s), %d changed function(s)\n", len(a.tests), len(d.ChangedFuncs))
	if err := a.failBeforePassAfter(ctx); err != nil {
		return nil, err
	}
	if err := a.staticSmells(); err != nil {
		a.warn("static analysis skipped: %v", err)
	}
	var outcomes []mutate.Outcome
	ran := false
	if !o.NoMutation && len(d.ChangedSourceFiles) > 0 {
		outcomes, err = a.mutation(ctx)
		if err != nil {
			return nil, err
		}
		ran = true
	}
	if !o.NoCoverage {
		a.coverage(ctx)
	}
	a.finish(outcomes, ran)
	a.rep.DurationSeconds = time.Since(start).Seconds()
	return a.rep, nil
}

func (a *auditor) warn(format string, args ...any) {
	a.rep.Warnings = append(a.rep.Warnings, fmt.Sprintf(format, args...))
}

// ---------------------------------------------------------------------------
// Check 1: fail before, pass after.

func (a *auditor) failBeforePassAfter(ctx context.Context) error {
	baseDir := filepath.Join(a.work, "base")
	patchedDir := filepath.Join(a.work, "patched")
	if err := fsx.CopyTree(a.o.Base, baseDir); err != nil {
		return err
	}
	// Overlay ONLY the agent's test files (and their testdata fixtures).
	if err := fsx.Overlay(a.o.Patched, baseDir, append(append([]string{}, a.d.AgentTestFiles...), a.d.FixtureFiles...)); err != nil {
		return err
	}
	if err := fsx.CopyTree(a.o.Patched, patchedDir); err != nil {
		return err
	}
	pkgs := a.agentPkgArgs()
	regex := gotest.RunRegex(a.testNames(a.tests))
	opts := func(dir string) gotest.Options {
		return gotest.Options{Dir: dir, Packages: pkgs, Run: regex, TestTimeout: a.o.TestTimeout, Deadline: a.o.TestTimeout + 3*time.Minute}
	}
	fmt.Fprintf(a.o.Log, "hollow: running agent tests on base (with agent tests overlaid) and on patched\n")
	var baseEx, patchedEx *gotest.Exec
	var berr, perr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); baseEx, berr = gotest.Run(ctx, opts(baseDir)) }()
	go func() { defer wg.Done(); patchedEx, perr = gotest.Run(ctx, opts(patchedDir)) }()
	wg.Wait()
	if err := errors.Join(berr, perr); err != nil {
		return err
	}
	for _, t := range a.tests {
		t.patched = runOf(patchedEx.Result, t)
		t.base = runOf(baseEx.Result, t)
	}
	// Tests that never reported (a sibling crashed the binary) are re-run
	// on their own.
	if err := a.rerunMissing(ctx, patchedDir, func(t *testState) *report.Run { return &t.patched }); err != nil {
		return err
	}
	lastBase, err := a.isolateNewAPI(ctx, baseDir, baseEx.Result)
	if err != nil {
		return err
	}
	return a.rerunMissing(ctx, lastBase, func(t *testState) *report.Run { return &t.base })
}

func (a *auditor) agentPkgArgs() []string {
	var out []string
	for _, d := range a.d.AgentTestDirs() {
		out = append(out, fsx.PkgArg(d))
	}
	return out
}

func (a *auditor) testNames(ts []*testState) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.tf.Name)
	}
	return out
}

// runOf extracts one test's outcome from a parsed run.
func runOf(res *gotest.Result, t *testState) report.Run {
	if res.BuildFailed(t.pkg) {
		r := report.Run{Status: verdict.StatusBuildError}
		if errs := res.CompileErrors(t.pkg); len(errs) > 0 {
			r.CompileError = errs[0].String()
		}
		return r
	}
	tr := res.Test(t.pkg, t.tf.Name)
	if tr == nil {
		return report.Run{Status: verdict.StatusNoResult}
	}
	r := report.Run{}
	subs := res.Subtests(t.pkg, t.tf.Name)
	r.Subtests = len(subs)
	for _, st := range subs {
		if st.Status == gotest.Fail {
			r.FailedSubtests = append(r.FailedSubtests, st.Name)
		}
	}
	switch tr.Status {
	case gotest.Pass:
		r.Status = verdict.StatusPass
	case gotest.Skip:
		r.Status = verdict.StatusSkip
	case gotest.Fail:
		r.Status = verdict.StatusFail
	default:
		r.Status = verdict.StatusNoResult
		if len(r.FailedSubtests) > 0 {
			r.Status = verdict.StatusFail // a subtest panicked and took the binary down
		}
	}
	if r.Status == verdict.StatusFail {
		lines := gotest.FailureLines(tr)
		for _, st := range subs {
			if len(lines) > 0 {
				break
			}
			if st.Status == gotest.Fail {
				lines = gotest.FailureLines(st)
			}
		}
		if len(lines) > 0 {
			r.Failure = lines[0]
		} else if tr.TimedOut {
			r.Failure = "test timed out"
		}
	}
	return r
}

func (a *auditor) rerunMissing(ctx context.Context, dir string, field func(*testState) *report.Run) error {
	for _, t := range a.tests {
		r := field(t)
		if r.Status != verdict.StatusNoResult {
			continue
		}
		ex, err := gotest.Run(ctx, gotest.Options{
			Dir: dir, Packages: []string{fsx.PkgArg(t.tf.Dir)}, Run: gotest.RunRegex([]string{t.tf.Name}),
			TestTimeout: a.o.TestTimeout, Deadline: a.o.TestTimeout + 3*time.Minute,
		})
		if err != nil {
			return err
		}
		nr := runOf(ex.Result, t)
		nr.Isolated = true
		if nr.Status == verdict.StatusNoResult && ex.ExitCode != 0 {
			nr.Status = verdict.StatusFail
			nr.Failure = "test binary crashed before reporting a result"
		}
		*r = nr
	}
	return nil
}

// isolateNewAPI handles agent test files that do not compile against base.
// Compiler errors are attributed to the test functions containing them;
// those tests are NEEDS_NEW_API candidates. If other agent tests in the same
// package compiled fine, the offending functions are removed and the rest
// are re-run on base so their fail-before result is still measured.
func (a *auditor) isolateNewAPI(ctx context.Context, baseDir string, res *gotest.Result) (string, error) {
	var cands []*testState
	for _, t := range a.tests {
		if t.base.Status == verdict.StatusBuildError {
			cands = append(cands, t)
		}
	}
	for round := 0; len(cands) > 0 && round < 4; round++ {
		byDir := map[string][]*testState{}
		var dirs []string
		for _, t := range cands {
			if byDir[t.tf.Dir] == nil {
				dirs = append(dirs, t.tf.Dir)
			}
			byDir[t.tf.Dir] = append(byDir[t.tf.Dir], t)
		}
		sort.Strings(dirs)
		var pending []*testState
		removed := map[string]map[string]bool{} // file -> test names to drop
		for _, dir := range dirs {
			inDir := byDir[dir]
			errs := res.CompileErrors(inDir[0].pkg)
			byTest := map[*testState]gotest.CompileError{}
			attributed := len(errs) > 0
			for _, e := range errs {
				hit := false
				for _, t := range inDir {
					if sameFile(e.File, t.tf.File) && e.Line >= t.tf.Line && e.Line <= t.tf.EndLine {
						if _, ok := byTest[t]; !ok {
							byTest[t] = e
						}
						hit = true
					}
				}
				if !hit {
					attributed = false
				}
			}
			first := ""
			if len(errs) > 0 {
				first = errs[0].String()
			}
			if !attributed || len(byTest) == len(inDir) {
				// Every test is implicated, or an error sits outside test
				// bodies (helpers, imports): no further isolation possible.
				for _, t := range inDir {
					t.base = report.Run{Status: verdict.StatusBuildError, CompileError: first, Isolated: round > 0}
					if e, ok := byTest[t]; ok {
						t.base.CompileError = e.String()
					}
				}
				continue
			}
			for _, t := range inDir {
				if e, ok := byTest[t]; ok {
					t.base = report.Run{Status: verdict.StatusBuildError, CompileError: e.String(), Isolated: round > 0}
					if removed[t.tf.File] == nil {
						removed[t.tf.File] = map[string]bool{}
					}
					removed[t.tf.File][t.tf.Name] = true
				} else {
					pending = append(pending, t)
				}
			}
		}
		if len(pending) == 0 {
			return baseDir, nil
		}
		// Drop the offending tests from a fresh copy of the base overlay and
		// re-run the others there.
		isoDir := filepath.Join(a.work, fmt.Sprintf("base-isolated-%d", round))
		if err := fsx.CopyTree(baseDir, isoDir); err != nil {
			return "", err
		}
		for file, names := range removed {
			p := filepath.Join(isoDir, filepath.FromSlash(file))
			src, err := os.ReadFile(p)
			if err != nil {
				return "", err
			}
			out, err := RemoveFuncs(src, names)
			if err != nil {
				return "", err
			}
			if err := os.WriteFile(p, out, 0o644); err != nil {
				return "", err
			}
		}
		fmt.Fprintf(a.o.Log, "hollow: %d agent test(s) need new API; re-running the other %d on base without them\n", countRemoved(removed), len(pending))
		pkgs := map[string]bool{}
		for _, t := range pending {
			pkgs[fsx.PkgArg(t.tf.Dir)] = true
		}
		var pkgList []string
		for p := range pkgs {
			pkgList = append(pkgList, p)
		}
		sort.Strings(pkgList)
		ex, err := gotest.Run(ctx, gotest.Options{
			Dir: isoDir, Packages: pkgList, Run: gotest.RunRegex(a.testNames(pending)),
			TestTimeout: a.o.TestTimeout, Deadline: a.o.TestTimeout + 3*time.Minute,
		})
		if err != nil {
			return "", err
		}
		cands = cands[:0]
		for _, t := range pending {
			t.base = runOf(ex.Result, t)
			t.base.Isolated = true
			if t.base.Status == verdict.StatusBuildError {
				cands = append(cands, t)
			}
		}
		res = ex.Result
		baseDir = isoDir
	}
	return baseDir, nil
}

func countRemoved(m map[string]map[string]bool) int {
	n := 0
	for _, s := range m {
		n += len(s)
	}
	return n
}

// sameFile compares a compiler-reported path with a module-relative one.
func sameFile(reported, rel string) bool {
	reported = filepath.ToSlash(strings.TrimPrefix(reported, "./"))
	return reported == rel || strings.HasSuffix(reported, "/"+rel) || path.Base(reported) == path.Base(rel) && !strings.Contains(reported, "/")
}

// RemoveFuncs deletes the named top-level functions from a Go file and drops
// imports that become unused.
func RemoveFuncs(src []byte, names map[string]bool) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var kept []ast.Decl
	type span struct{ from, to token.Pos }
	var gone []span
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && names[fd.Name.Name] {
			from := fd.Pos()
			if fd.Doc != nil {
				from = fd.Doc.Pos()
			}
			gone = append(gone, span{from, fd.End()})
			continue
		}
		kept = append(kept, d)
	}
	f.Decls = kept
	var comments []*ast.CommentGroup
	for _, cg := range f.Comments {
		inside := false
		for _, s := range gone {
			if cg.Pos() >= s.from && cg.End() <= s.to {
				inside = true
			}
		}
		if !inside {
			comments = append(comments, cg)
		}
	}
	f.Comments = comments
	pruneImports(f)
	return gosrc.Format(fset, f)
}

func pruneImports(f *ast.File) {
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})
	keep := func(spec *ast.ImportSpec) bool {
		p := strings.Trim(spec.Path.Value, "\"`")
		name := path.Base(p)
		if len(name) > 1 && name[0] == 'v' && strings.Trim(name[1:], "0123456789") == "" {
			name = path.Base(path.Dir(p))
		}
		if spec.Name != nil {
			if spec.Name.Name == "_" || spec.Name.Name == "." {
				return true
			}
			name = spec.Name.Name
		}
		return used[name]
	}
	var decls []ast.Decl
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			decls = append(decls, d)
			continue
		}
		var specs []ast.Spec
		for _, s := range gd.Specs {
			if keep(s.(*ast.ImportSpec)) {
				specs = append(specs, s)
			}
		}
		if len(specs) == 0 {
			continue
		}
		gd.Specs = specs
		decls = append(decls, gd)
	}
	f.Decls = decls
	var imports []*ast.ImportSpec
	for _, im := range f.Imports {
		if keep(im) {
			imports = append(imports, im)
		}
	}
	f.Imports = imports
}
