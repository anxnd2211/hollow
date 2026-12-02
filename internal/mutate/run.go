package mutate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"hollow/internal/fsx"
	"hollow/internal/gotest"
)

// TestRef names a top-level test in a package (import path).
type TestRef struct {
	Package string `json:"package"`
	Name    string `json:"name"`
}

// Config controls a mutation run.
type Config struct {
	Root     string   // module tree to mutate (copied once per worker, never written)
	WorkDir  string   // parent directory for worker copies
	Packages []string // go test package arguments, e.g. "./pager"
	// Agent and Existing are the two test sets whose kills are attributed
	// separately: the agent's tests and the repository's pre-existing tests.
	Agent    []TestRef
	Existing []TestRef
	Workers  int
	// TestTimeout is the per-mutant -timeout for the test binary; Deadline
	// bounds the whole go command (compile included).
	TestTimeout time.Duration
	Deadline    time.Duration
	Progress    func(done, total int)
}

// Outcome is the result of running both test sets against one mutant.
type Outcome struct {
	Mutant
	Viable           bool     `json:"viable"`
	AgentKilled      bool     `json:"agent_killed"`
	KilledBy         []string `json:"killed_by,omitempty"`
	ExistingKilled   bool     `json:"existing_killed"`
	ExistingKilledBy []string `json:"existing_killed_by,omitempty"`
	TimedOut         bool     `json:"timed_out,omitempty"`
	Note             string   `json:"note,omitempty"`
}

// Run evaluates every mutant. Each worker owns one copy of the module and
// swaps the mutated file in and out, so no two go commands share a tree.
func Run(ctx context.Context, cfg Config, mutants []Mutant) ([]Outcome, error) {
	out := make([]Outcome, len(mutants))
	if len(mutants) == 0 {
		return out, nil
	}
	workers := cfg.Workers
	if workers < 1 {
		workers = 1
	}
	if workers > len(mutants) {
		workers = len(mutants)
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	done := 0
	for w := 0; w < workers; w++ {
		dir := filepath.Join(cfg.WorkDir, fmt.Sprintf("worker-%d", w))
		if err := fsx.CopyTree(cfg.Root, dir); err != nil {
			return nil, err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				o, err := evaluate(ctx, cfg, dir, mutants[i])
				mu.Lock()
				if err != nil && firstErr == nil {
					firstErr = err
				}
				out[i] = o
				done++
				if cfg.Progress != nil {
					cfg.Progress(done, len(mutants))
				}
				mu.Unlock()
			}
		}()
	}
	for i := range mutants {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return out, firstErr
	}
	return out, ctx.Err()
}

func evaluate(ctx context.Context, cfg Config, dir string, m Mutant) (Outcome, error) {
	o := Outcome{Mutant: m}
	path := filepath.Join(dir, filepath.FromSlash(m.File))
	orig, err := os.ReadFile(path)
	if err != nil {
		return o, err
	}
	if err := os.WriteFile(path, m.Src, 0o644); err != nil {
		return o, err
	}
	defer os.WriteFile(path, orig, 0o644)

	all := append(append([]TestRef{}, cfg.Agent...), cfg.Existing...)
	ex, err := cfg.run(ctx, dir, all)
	if err != nil {
		return o, err
	}
	res := ex.Result
	if res.AnyBuildFailed() {
		o.Note = "does not compile"
		for pkg := range res.Packages {
			if errs := res.CompileErrors(pkg); len(errs) > 0 {
				o.Note = "does not compile: " + errs[0].Msg
				break
			}
		}
		return o, nil
	}
	o.Viable = true
	if ex.Killed {
		// The go command blew its wall-clock deadline: the mutant hangs in a
		// way -timeout did not catch. Every test that would run hangs too.
		o.TimedOut = true
		o.AgentKilled = len(cfg.Agent) > 0
		o.ExistingKilled = len(cfg.Existing) > 0
		o.Note = "timed out"
		return o, nil
	}
	o.TimedOut = timedOut(res)

	var complete bool
	o.AgentKilled, o.KilledBy, complete = judge(res, cfg.Agent)
	if !o.AgentKilled && !complete {
		// Another test crashed the binary before these ran: run them alone.
		if o.AgentKilled, o.KilledBy, err = cfg.rerun(ctx, dir, cfg.Agent, &o); err != nil {
			return o, err
		}
	}
	o.ExistingKilled, o.ExistingKilledBy, complete = judge(res, cfg.Existing)
	if !o.ExistingKilled && !complete {
		if o.ExistingKilled, o.ExistingKilledBy, err = cfg.rerun(ctx, dir, cfg.Existing, &o); err != nil {
			return o, err
		}
	}
	if o.TimedOut && o.Note == "" {
		o.Note = "timed out"
	}
	return o, nil
}

func (cfg Config) run(ctx context.Context, dir string, set []TestRef) (*gotest.Exec, error) {
	names := make([]string, 0, len(set))
	for _, t := range set {
		names = append(names, t.Name)
	}
	return gotest.Run(ctx, gotest.Options{
		Dir:         dir,
		Packages:    cfg.Packages,
		Run:         gotest.RunRegex(names),
		TestTimeout: cfg.TestTimeout,
		Deadline:    cfg.Deadline,
	})
}

func (cfg Config) rerun(ctx context.Context, dir string, set []TestRef, o *Outcome) (bool, []string, error) {
	ex, err := cfg.run(ctx, dir, set)
	if err != nil {
		return false, nil, err
	}
	if ex.Killed {
		o.TimedOut = true
		return true, []string{"(timed out)"}, nil
	}
	if timedOut(ex.Result) {
		o.TimedOut = true
	}
	killed, by, complete := judge(ex.Result, set)
	if !killed && !complete {
		for _, p := range ex.Result.Packages {
			if p.Status == gotest.Fail {
				return true, []string{"(test binary crashed)"}, nil
			}
		}
	}
	return killed, by, nil
}

// judge reports whether any test in set failed, which ones, and whether
// every test in set produced a result.
func judge(r *gotest.Result, set []TestRef) (killed bool, by []string, complete bool) {
	complete = true
	for _, t := range set {
		tr := r.Test(t.Package, t.Name)
		failed := tr != nil && tr.Status == gotest.Fail
		if !failed {
			// A panicking subtest takes the binary down before its parent
			// reports, so look at subtests too.
			for _, st := range r.Subtests(t.Package, t.Name) {
				if st.Status == gotest.Fail {
					failed = true
					break
				}
			}
		}
		if failed {
			killed = true
			by = append(by, t.Name)
			continue
		}
		if tr == nil || tr.Status == gotest.NoResult {
			complete = false
		}
	}
	return killed, by, complete
}

func timedOut(r *gotest.Result) bool {
	for _, p := range r.Packages {
		if p.TimedOut {
			return true
		}
	}
	return false
}
