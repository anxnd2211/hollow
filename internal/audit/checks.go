package audit

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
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

// ---------------------------------------------------------------------------
// Check 3: static smells.

func (a *auditor) staticSmells() error {
	fset := token.NewFileSet()
	parseDir := func(dir string, tests bool) ([]*ast.File, error) {
		entries, err := os.ReadDir(filepath.Join(a.o.Patched, filepath.FromSlash(dir)))
		if err != nil {
			return nil, err
		}
		var out []*ast.File
		for _, e := range entries {
			n := e.Name()
			if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") != tests {
				continue
			}
			rel := path.Join(dir, n)
			src, err := os.ReadFile(filepath.Join(a.o.Patched, filepath.FromSlash(rel)))
			if err != nil {
				return nil, err
			}
			f, err := parser.ParseFile(fset, rel, src, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return nil, err
			}
			out = append(out, f)
		}
		return out, nil
	}
	srcDirs := map[string]bool{}
	for _, d := range a.d.AgentTestDirs() {
		srcDirs[d] = true
	}
	for _, f := range a.d.ChangedSourceFiles {
		srcDirs[fsx.Dir(f)] = true
	}
	var srcFiles []*ast.File
	for d := range srcDirs {
		fs, err := parseDir(d, false)
		if err != nil {
			return err
		}
		srcFiles = append(srcFiles, fs...)
	}
	changed := a.changedForSmells(fset, srcFiles)
	for _, dir := range a.d.AgentTestDirs() {
		testFiles, err := parseDir(dir, true)
		if err != nil {
			return err
		}
		pkg := smells.NewPackage(fset, testFiles, srcFiles, changed)
		for _, t := range a.tests {
			if t.tf.Dir != dir {
				continue
			}
			file, fd := findTest(fset, testFiles, t.tf)
			if fd == nil {
				continue
			}
			t.analysis = pkg.Analyze(file, fd)
			if t.patched.Status == verdict.StatusSkip && !t.analysis.Has(smells.Skipped) {
				t.analysis.Smells = append(t.analysis.Smells, smells.Smell{
					Kind: smells.Skipped, Line: t.tf.Line,
					Detail: "the test reported SKIP when run on the patched code, so its assertions never ran",
				})
				t.analysis.Hollowing = true
			}
		}
	}
	return nil
}

// changedForSmells lists the changed functions for the smell analysis. When
// a file changed without any function changing (a constant, say), every
// function in that file stands in for "the changed code".
func (a *auditor) changedForSmells(fset *token.FileSet, srcFiles []*ast.File) []smells.Changed {
	var out []smells.Changed
	for _, f := range a.d.ChangedFuncs {
		out = append(out, smells.Changed{Ident: f.Ident, Display: f.Name})
	}
	unattributed := map[string]bool{}
	for _, f := range a.d.UnattributedChanges {
		unattributed[f] = true
	}
	for _, f := range srcFiles {
		name := filepath.ToSlash(fset.Position(f.Pos()).Filename)
		if !unattributed[name] {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				out = append(out, smells.Changed{Ident: fd.Name.Name, Display: gosrc.FuncName(fd)})
			}
		}
	}
	return out
}

func findTest(fset *token.FileSet, files []*ast.File, tf diff.TestFunc) (*ast.File, *ast.FuncDecl) {
	for _, f := range files {
		if filepath.ToSlash(fset.Position(f.Pos()).Filename) != tf.File {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == tf.Name {
				return f, fd
			}
		}
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// Check 2: mutation score.

func (a *auditor) mutation(ctx context.Context) ([]mutate.Outcome, error) {
	keep := map[string]map[string]bool{} // file -> func display names
	for _, f := range a.d.ChangedFuncs {
		if keep[f.File] == nil {
			keep[f.File] = map[string]bool{}
		}
		keep[f.File][f.Name] = true
	}
	allFuncs := map[string]bool{}
	for _, f := range a.d.UnattributedChanges {
		allFuncs[f] = true
	}
	var mutants []mutate.Mutant
	sites := 0
	for _, file := range a.d.ChangedSourceFiles {
		src, err := os.ReadFile(filepath.Join(a.o.Patched, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		var filter func(string) bool
		if a.o.Scope != "file" && !allFuncs[file] {
			names := keep[file]
			if len(names) == 0 {
				continue
			}
			filter = func(n string) bool { return names[n] }
		}
		ms, n, err := mutate.Generate(file, src, filter, a.o.MaxMutantsPerFile)
		if err != nil {
			a.warn("could not mutate %s: %v", file, err)
			continue
		}
		if a.o.MaxMutantsPerFile > 0 && n > a.o.MaxMutantsPerFile {
			a.warn("%s has %d mutation sites; capped at %d (evenly sampled)", file, n, a.o.MaxMutantsPerFile)
		}
		sites += n
		mutants = append(mutants, ms...)
	}
	for i := range mutants {
		mutants[i].ID = i + 1
	}
	a.rep.Mutation = report.Mutation{Enabled: true, Scope: a.o.Scope, Sites: sites, Generated: len(mutants), AgentKillRatio: -1, ExistingKillRatio: -1}
	if len(mutants) == 0 {
		return nil, nil
	}

	dirs := map[string]bool{}
	for _, d := range a.d.AgentTestDirs() {
		dirs[d] = true
	}
	for _, m := range mutants {
		dirs[fsx.Dir(m.File)] = true
	}
	var pkgs []string
	for d := range dirs {
		pkgs = append(pkgs, fsx.PkgArg(d))
	}
	sort.Strings(pkgs)

	var agent, existing []mutate.TestRef
	for _, t := range a.tests {
		if t.patched.Status == verdict.StatusPass {
			agent = append(agent, mutate.TestRef{Package: t.pkg, Name: t.tf.Name})
		}
	}
	for _, t := range a.d.ExistingTests {
		if dirs[t.Dir] {
			existing = append(existing, mutate.TestRef{Package: gosrc.ImportPath(a.d.ModulePath, t.Dir), Name: t.Name})
		}
	}
	if len(agent) == 0 && len(existing) == 0 {
		return nil, nil
	}

	// Unmutated baseline: which tests pass, and how long a run takes.
	patchedDir := filepath.Join(a.work, "patched")
	names := make([]string, 0, len(agent)+len(existing))
	for _, r := range append(append([]mutate.TestRef{}, agent...), existing...) {
		names = append(names, r.Name)
	}
	baseline, err := gotest.Run(ctx, gotest.Options{Dir: patchedDir, Packages: pkgs, Run: gotest.RunRegex(names), TestTimeout: a.o.TestTimeout, Deadline: a.o.TestTimeout + 3*time.Minute})
	if err != nil {
		return nil, err
	}
	passing := func(refs []mutate.TestRef) []mutate.TestRef {
		var out []mutate.TestRef
		for _, r := range refs {
			if tr := baseline.Result.Test(r.Package, r.Name); tr != nil && tr.Status == gotest.Pass {
				out = append(out, r)
			}
		}
		return out
	}
	agent = passing(agent)
	before := len(existing)
	existing = passing(existing)
	if len(existing) < before {
		a.warn("%d pre-existing test(s) do not pass on the patched code and are left out of the mutation comparison", before-len(existing))
	}
	a.rep.Mutation.ExistingTests = len(existing)

	timeout := a.o.MutantTimeout
	if timeout <= 0 {
		elapsed := 0.0
		for _, p := range baseline.Result.Packages {
			elapsed += p.Elapsed
		}
		timeout = time.Duration(10 * elapsed * float64(time.Second))
		timeout = min(max(timeout, 10*time.Second), 2*time.Minute)
	}
	a.rep.Mutation.TestTimeout = timeout.String()
	fmt.Fprintf(a.o.Log, "hollow: %d mutant(s) from %d site(s), %d worker(s), per-mutant timeout %s\n", len(mutants), sites, a.o.Workers, timeout)
	last := time.Now()
	outcomes, err := mutate.Run(ctx, mutate.Config{
		Root:        patchedDir,
		WorkDir:     filepath.Join(a.work, "mutants"),
		Packages:    pkgs,
		Agent:       agent,
		Existing:    existing,
		Workers:     a.o.Workers,
		TestTimeout: timeout,
		Deadline:    timeout + 3*time.Minute,
		Progress: func(done, total int) {
			if done == total || time.Since(last) > 5*time.Second {
				last = time.Now()
				fmt.Fprintf(a.o.Log, "hollow: mutants %d/%d\n", done, total)
			}
		},
	}, mutants)
	if err != nil {
		return nil, err
	}
	return outcomes, nil
}

// ---------------------------------------------------------------------------
// Coverage of the fixed lines, per agent test.

func (a *auditor) coverage(ctx context.Context) {
	type target struct {
		file  string // import-path-qualified, as in cover profiles
		lines []int
	}
	var targets []target
	pkgSet := map[string]bool{}
	for _, f := range a.d.ChangedFuncs {
		ip := gosrc.ImportPath(a.d.ModulePath, f.Dir)
		pkgSet[ip] = true
		targets = append(targets, target{file: ip + "/" + path.Base(f.File), lines: f.ChangedLines})
	}
	if len(targets) == 0 {
		return
	}
	var coverpkg []string
	for p := range pkgSet {
		coverpkg = append(coverpkg, p)
	}
	sort.Strings(coverpkg)
	patchedDir := filepath.Join(a.work, "patched")
	sem := make(chan struct{}, a.o.Workers)
	var wg sync.WaitGroup
	for i, t := range a.tests {
		if t.patched.Status != verdict.StatusPass {
			continue
		}
		wg.Add(1)
		go func(i int, t *testState) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			prof := filepath.Join(a.work, fmt.Sprintf("cover-%d.out", i))
			ex, err := gotest.Run(ctx, gotest.Options{
				Dir: patchedDir, Packages: []string{fsx.PkgArg(t.tf.Dir)}, Run: gotest.RunRegex([]string{t.tf.Name}),
				TestTimeout: a.o.TestTimeout, Deadline: a.o.TestTimeout + 3*time.Minute,
				ExtraArgs: []string{"-coverprofile=" + prof, "-coverpkg=" + strings.Join(coverpkg, ",")},
			})
			if err != nil || ex.Result.AnyBuildFailed() {
				return
			}
			fh, err := os.Open(prof)
			if err != nil {
				return
			}
			defer fh.Close()
			blocks, err := gotest.ParseCoverProfile(fh)
			if err != nil {
				return
			}
			instrumented, covered := false, false
			for _, tg := range targets {
				inst := gotest.InstrumentedLines(blocks, tg.file)
				cov := gotest.CoveredLines(blocks, tg.file)
				for _, l := range tg.lines {
					if inst[l] {
						instrumented = true
						if cov[l] {
							covered = true
						}
					}
				}
			}
			if instrumented {
				t.covered = &covered
			}
		}(i, t)
	}
	wg.Wait()
}

// ---------------------------------------------------------------------------
// Verdicts and report assembly.

func (a *auditor) finish(outcomes []mutate.Outcome, ran bool) {
	m := &a.rep.Mutation
	if !ran {
		m.Enabled = false
		m.AgentKillRatio, m.ExistingKillRatio = -1, -1
	}
	kills := map[string]int{}
	var viable []mutate.Outcome
	for _, o := range outcomes {
		m.Mutants = append(m.Mutants, report.Mutant{
			ID: o.ID, File: o.File, Line: o.Line, Func: o.Func, Operator: string(o.Operator),
			Original: o.Original, Replacement: o.Replacement, Viable: o.Viable,
			KilledByAgent: o.KilledBy, KilledExisting: o.ExistingKilled, TimedOut: o.TimedOut, Note: o.Note,
		})
		if !o.Viable {
			m.Unviable++
			continue
		}
		viable = append(viable, o)
		m.Viable++
		if o.AgentKilled {
			m.AgentKilled++
		}
		if o.ExistingKilled {
			m.ExistingKilled++
		}
		for _, n := range o.KilledBy {
			kills[n]++
		}
	}
	if ran {
		m.AgentKillRatio = verdict.KillRatio(m.AgentKilled, m.Viable)
		m.ExistingKillRatio = verdict.KillRatio(m.ExistingKilled, m.Viable)
	}

	// Rank mutants for explanations: ones another test kills are provably
	// not equivalent, and ones on a changed line sit where the fix did.
	changedLine := map[string]map[int]bool{}
	for _, f := range a.d.ChangedFuncs {
		if changedLine[f.File] == nil {
			changedLine[f.File] = map[int]bool{}
		}
		for _, l := range f.ChangedLines {
			changedLine[f.File][l] = true
		}
	}
	ranked := func(self string, include func(mutate.Outcome) bool) []string {
		type r struct {
			score int
			text  string
		}
		var rs []r
		for _, o := range viable {
			if !include(o) {
				continue
			}
			score := 0
			if changedLine[o.File][o.Line] {
				score++
			}
			killedElsewhere := o.ExistingKilled
			for _, k := range o.KilledBy {
				if k != self {
					killedElsewhere = true
				}
			}
			if killedElsewhere {
				score += 2
			}
			rs = append(rs, r{score, o.Short()})
		}
		sort.SliceStable(rs, func(i, j int) bool { return rs[i].score > rs[j].score })
		out := make([]string, len(rs))
		for i, x := range rs {
			out[i] = x.text
		}
		return out
	}

	in := verdict.SuiteInput{Tests: len(a.tests), MutationRan: ran, Viable: m.Viable, AgentKilled: m.AgentKilled}
	var stories []verdict.TestStory
	for _, t := range a.tests {
		t.kills = kills[t.tf.Name]
		t.verdict = verdict.Classify(t.base.Status, t.patched.Status)
		t.credible = verdict.Credible(verdict.Evidence{
			Verdict: t.verdict, Hollowing: t.analysis.Hollowing, Kills: t.kills, Viable: m.Viable, MutationRan: ran,
		})
		if t.credible {
			in.Credible++
		}
		if t.verdict == verdict.Broken {
			in.Broken++
		}
		name := t.tf.Name
		missed := ranked(name, func(o mutate.Outcome) bool { return !containsStr(o.KilledBy, name) })
		story := verdict.TestStory{
			Name: t.tf.Name, File: t.tf.File, Line: t.tf.Line, Verdict: t.verdict, Credible: t.credible,
			BaseFailure: t.base.Failure, BaseFailedSubtests: t.base.FailedSubtests, Subtests: t.base.Subtests,
			PatchedFailure: t.patched.Failure, SkippedAtRuntime: t.patched.Status == verdict.StatusSkip,
			Smells: t.analysis.Smells, Hollowing: t.analysis.Hollowing,
			MutationRan: ran, Kills: t.kills, Viable: m.Viable, Missed: missed,
			FixSite: a.fixSite, FixCovered: t.covered,
		}
		switch t.verdict {
		case verdict.NeedsNewAPI:
			story.CompileError = t.base.CompileError
		case verdict.Broken:
			story.CompileError = t.patched.CompileError
		}
		stories = append(stories, story)
		smellsOut := t.analysis.Smells
		if smellsOut == nil {
			smellsOut = []smells.Smell{}
		}
		a.rep.Tests = append(a.rep.Tests, report.Test{
			Name: t.tf.Name, Package: t.pkg, File: t.tf.File, Line: t.tf.Line, Kind: string(t.tf.Kind),
			Verdict: t.verdict, Credible: t.credible, Base: t.base, Patched: t.patched,
			Smells: smellsOut, Hollowing: t.analysis.Hollowing, Assertions: t.analysis.Assertions,
			CallsChanged: t.analysis.CallsChanged, MutantsKilled: t.kills, FixCovered: t.covered,
			Explanation: verdict.ExplainTest(story),
		})
	}
	suite := verdict.DecideSuite(in, a.o.Thresholds)
	survivors := ranked("", func(o mutate.Outcome) bool { return !o.AgentKilled })
	a.rep.Suite = report.Suite{
		Verdict: suite,
		Explanation: verdict.ExplainSuite(verdict.SuiteStory{
			Verdict: suite, Tests: stories, MutationRan: ran, Viable: m.Viable, AgentKilled: m.AgentKilled,
			ExistingKilled: m.ExistingKilled, ExistingTests: m.ExistingTests, Survivors: survivors,
			Thresholds: a.o.Thresholds, FixSite: a.fixSite,
		}),
		CredibleTests: []string{},
	}
	for _, t := range a.tests {
		if t.credible {
			a.rep.Suite.CredibleTests = append(a.rep.Suite.CredibleTests, t.tf.Name)
		}
	}
	if a.rep.Tests == nil {
		a.rep.Tests = []report.Test{}
	}
	if m.Mutants == nil {
		m.Mutants = []report.Mutant{}
	}
}

func containsStr(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func buildChange(d *diff.Result) report.Change {
	c := report.Change{
		SourceFiles:   append([]string{}, d.ChangedSourceFiles...),
		TestFiles:     append([]string{}, d.AgentTestFiles...),
		ExistingTests: len(d.ExistingTests),
		Unattributed:  d.UnattributedChanges,
		ChangedFuncs:  []report.Func{},
	}
	for _, f := range d.ChangedFuncs {
		c.ChangedFuncs = append(c.ChangedFuncs, report.Func{
			Name: f.Name, File: f.File, Line: f.Line, Kind: string(f.Kind), ChangedLines: f.ChangedLines, ChangedText: f.ChangedText,
		})
	}
	return c
}

// describeFix names where the fix landed, for explanations:
// "pager.go:33 in Paginate (`end = len(items)`)". Modified functions come
// before added ones; at most two are named.
func describeFix(d *diff.Result) string {
	funcs := append([]diff.Func(nil), d.ChangedFuncs...)
	sort.SliceStable(funcs, func(i, j int) bool { return funcs[i].Kind == diff.Modified && funcs[j].Kind != diff.Modified })
	var parts []string
	for _, f := range funcs {
		if len(parts) == 2 {
			break
		}
		if f.Kind == diff.Added {
			parts = append(parts, fmt.Sprintf("the new function %s (%s:%d)", f.Name, f.File, f.Line))
			continue
		}
		if len(f.ChangedLines) == 0 {
			parts = append(parts, fmt.Sprintf("%s:%d in %s", f.File, f.Line, f.Name))
			continue
		}
		text := f.ChangedText[0]
		if len(text) > 60 {
			text = text[:57] + "..."
		}
		parts = append(parts, fmt.Sprintf("%s:%d in %s (`%s`)", f.File, f.ChangedLines[0], f.Name, text))
	}
	if len(parts) == 0 {
		if len(d.UnattributedChanges) > 0 {
			return strings.Join(d.UnattributedChanges, ", ")
		}
		return "the changed code"
	}
	return strings.Join(parts, " and ")
}
