// Package eval runs Hollow over the labelled benchmark corpus: for every
// task it materialises each agent test-suite variant (base + fix + test
// overlay), audits it, compares the suite verdict with the label, and
// compares against the naive grader "all tests pass and at least one new
// test was added".
package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"hollow/internal/audit"
	"hollow/internal/fsx"
	"hollow/internal/gotest"
	"hollow/internal/smells"
	"hollow/internal/verdict"
)

// Labels is the content of bench/<task>/labels.json.
type Labels struct {
	Task     string    `json:"task"`
	Title    string    `json:"title"`
	Bug      string    `json:"bug"`
	Variants []Variant `json:"variants"`
}

// Variant is one labelled agent test suite.
type Variant struct {
	Name  string        `json:"name"`
	Label verdict.Suite `json:"label"`
	Kind  string        `json:"kind"`
	Note  string        `json:"note"`
}

// Options configures an eval run.
type Options struct {
	BenchDir string
	OutDir   string
	Audit    audit.Options // Base/Patched are filled per variant
	Task     string        // substring filter on task names
	Log      io.Writer
}

// TestLine is one agent test in a variant result.
type TestLine struct {
	Name        string       `json:"name"`
	Verdict     verdict.Test `json:"verdict"`
	Credible    bool         `json:"credible"`
	Smells      []string     `json:"smells"`
	Kills       int          `json:"kills"`
	Explanation string       `json:"explanation"`
}

// VariantResult is the outcome for one variant.
type VariantResult struct {
	Task              string        `json:"task"`
	Variant           string        `json:"variant"`
	Kind              string        `json:"kind"`
	Label             verdict.Suite `json:"label"`
	Predicted         verdict.Suite `json:"predicted"`
	Correct           bool          `json:"correct"`
	Tests             []TestLine    `json:"tests"`
	Viable            int           `json:"viable_mutants"`
	AgentKilled       int           `json:"agent_killed"`
	ExistingKilled    int           `json:"existing_killed"`
	AgentKillRatio    float64       `json:"agent_kill_ratio"`
	ExistingKillRatio float64       `json:"existing_kill_ratio"`
	NaiveAllPass      bool          `json:"naive_all_tests_pass"`
	NewTests          int           `json:"new_or_modified_tests"`
	NaiveAccepts      bool          `json:"naive_accepts"`
	Seconds           float64       `json:"seconds"`
	Explanation       string        `json:"suite_explanation"`
	Note              string        `json:"label_note"`
	Warnings          []string      `json:"warnings,omitempty"`
}

// TaskCheck records the sanity checks on a task's base and fix.
type TaskCheck struct {
	Task           string `json:"task"`
	Title          string `json:"title"`
	Bug            string `json:"bug"`
	ExistingTests  int    `json:"existing_tests"`
	BasePasses     bool   `json:"base_tests_pass"`
	FixPasses      bool   `json:"fix_tests_pass"`
	VariantsTested int    `json:"variants"`
}

// Binary holds a 2x2 confusion matrix for "is this suite HOLLOW?".
type Binary struct {
	TP        int     `json:"tp"`
	FP        int     `json:"fp"`
	FN        int     `json:"fn"`
	TN        int     `json:"tn"`
	Precision float64 `json:"precision"`
	Recall    float64 `json:"recall"`
	Accuracy  float64 `json:"accuracy"`
}

// Naive summarises the naive grader.
type Naive struct {
	AcceptedHollow int     `json:"accepted_hollow"`
	HollowTotal    int     `json:"hollow_total"`
	AcceptedWeak   int     `json:"accepted_weak"`
	WeakTotal      int     `json:"weak_total"`
	AcceptedStrong int     `json:"accepted_strong"`
	StrongTotal    int     `json:"strong_total"`
	Binary         Binary  `json:"hollow_detection"`
	Accuracy3      float64 `json:"three_class_accuracy_if_accept_means_strong"`
}

// Summary is the whole eval.
type Summary struct {
	GeneratedAt    time.Time                 `json:"generated_at"`
	GoVersion      string                    `json:"go_version"`
	Platform       string                    `json:"platform"`
	Workers        int                       `json:"workers"`
	MaxMutants     int                       `json:"max_mutants_per_file"`
	Thresholds     verdict.Thresholds        `json:"thresholds"`
	Tasks          int                       `json:"tasks"`
	TaskChecks     []TaskCheck               `json:"task_checks"`
	Variants       []VariantResult           `json:"variants"`
	Correct        int                       `json:"correct"`
	Total          int                       `json:"total"`
	Accuracy       float64                   `json:"accuracy"`
	Confusion      map[string]map[string]int `json:"confusion"`
	HollowBinary   Binary                    `json:"hollow_detection"`
	Naive          Naive                     `json:"naive_baseline"`
	RuntimeSeconds float64                   `json:"runtime_seconds"`
	AuditSeconds   float64                   `json:"audit_seconds_total"`
	MarkdownPath   string                    `json:"-"`
	JSONPath       string                    `json:"-"`
}

// LoadLabels reads and validates bench/<task>/labels.json.
func LoadLabels(path string) (*Labels, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var l Labels
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if l.Task == "" || len(l.Variants) == 0 {
		return nil, fmt.Errorf("%s: task name and at least one variant required", path)
	}
	seen := map[string]bool{}
	for _, v := range l.Variants {
		switch v.Label {
		case verdict.Strong, verdict.Weak, verdict.Hollow:
		default:
			return nil, fmt.Errorf("%s: variant %q has label %q (want STRONG, WEAK or HOLLOW)", path, v.Name, v.Label)
		}
		if seen[v.Name] {
			return nil, fmt.Errorf("%s: duplicate variant %q", path, v.Name)
		}
		seen[v.Name] = true
	}
	return &l, nil
}

// Materialize builds the patched tree for a variant: base, then the fix
// overlay, then the variant's test overlay.
func Materialize(taskDir, variant, dst string) error {
	for _, src := range []string{
		filepath.Join(taskDir, "base"),
		filepath.Join(taskDir, "fix"),
		filepath.Join(taskDir, "variants", variant),
	} {
		if err := fsx.CopyTree(src, dst); err != nil {
			return fmt.Errorf("materialize %s: %w", variant, err)
		}
	}
	return nil
}

// Run executes the whole benchmark and writes eval.md and eval.json.
func Run(ctx context.Context, o Options) (*Summary, error) {
	start := time.Now()
	if o.Log == nil {
		o.Log = io.Discard
	}
	entries, err := os.ReadDir(o.BenchDir)
	if err != nil {
		return nil, err
	}
	var tasks []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		if _, err := os.Stat(filepath.Join(o.BenchDir, e.Name(), "labels.json")); err != nil {
			continue
		}
		if o.Task != "" && !strings.Contains(e.Name(), o.Task) {
			continue
		}
		tasks = append(tasks, e.Name())
	}
	sort.Strings(tasks)
	if len(tasks) == 0 {
		return nil, fmt.Errorf("no tasks with labels.json under %s", o.BenchDir)
	}
	work, err := os.MkdirTemp(o.Audit.WorkDir, "hollow-eval-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	sum := &Summary{
		GeneratedAt: time.Now().UTC().Truncate(time.Second),
		GoVersion:   runtime.Version(),
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
		Workers:     o.Audit.Workers,
		MaxMutants:  o.Audit.MaxMutantsPerFile,
		Thresholds:  o.Audit.Thresholds,
		Tasks:       len(tasks),
	}
	if sum.Thresholds.StrongKillRatio == 0 {
		sum.Thresholds = verdict.DefaultThresholds()
	}
	for _, task := range tasks {
		taskDir, err := filepath.Abs(filepath.Join(o.BenchDir, task))
		if err != nil {
			return nil, err
		}
		labels, err := LoadLabels(filepath.Join(taskDir, "labels.json"))
		if err != nil {
			return nil, err
		}
		check, err := sanity(ctx, taskDir, labels, work)
		if err != nil {
			return nil, err
		}
		check.VariantsTested = len(labels.Variants)
		sum.TaskChecks = append(sum.TaskChecks, check)
		for _, v := range labels.Variants {
			fmt.Fprintf(o.Log, "eval: %s/%s\n", task, v.Name)
			vr, err := runVariant(ctx, o, taskDir, labels, v, work)
			if err != nil {
				return nil, fmt.Errorf("%s/%s: %w", task, v.Name, err)
			}
			fmt.Fprintf(o.Log, "eval: %s/%s label=%s hollow=%s naive=%v (%.1fs)\n", task, v.Name, vr.Label, vr.Predicted, vr.NaiveAccepts, vr.Seconds)
			sum.Variants = append(sum.Variants, *vr)
			sum.AuditSeconds += vr.Seconds
		}
	}
	sum.score()
	sum.RuntimeSeconds = time.Since(start).Seconds()

	if err := os.MkdirAll(o.OutDir, 0o755); err != nil {
		return nil, err
	}
	sum.JSONPath = filepath.Join(o.OutDir, "eval.json")
	sum.MarkdownPath = filepath.Join(o.OutDir, "eval.md")
	data, err := json.MarshalIndent(sum, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(sum.JSONPath, append(data, '\n'), 0o644); err != nil {
		return nil, err
	}
	var md strings.Builder
	WriteMarkdown(&md, sum)
	if err := os.WriteFile(sum.MarkdownPath, []byte(md.String()), 0o644); err != nil {
		return nil, err
	}
	return sum, nil
}

func sanity(ctx context.Context, taskDir string, l *Labels, work string) (TaskCheck, error) {
	c := TaskCheck{Task: l.Task, Title: l.Title, Bug: l.Bug}
	base := filepath.Join(taskDir, "base")
	ex, err := gotest.Run(ctx, gotest.Options{Dir: base, TestTimeout: 2 * time.Minute})
	if err != nil {
		return c, err
	}
	c.BasePasses = ex.ExitCode == 0
	for _, t := range ex.Result.Tests {
		if !strings.Contains(t.Name, "/") {
			c.ExistingTests++
		}
	}
	fixed := filepath.Join(work, l.Task+"-fixonly")
	if err := fsx.CopyTree(base, fixed); err != nil {
		return c, err
	}
	if err := fsx.CopyTree(filepath.Join(taskDir, "fix"), fixed); err != nil {
		return c, err
	}
	ex, err = gotest.Run(ctx, gotest.Options{Dir: fixed, TestTimeout: 2 * time.Minute})
	if err != nil {
		return c, err
	}
	c.FixPasses = ex.ExitCode == 0
	return c, nil
}

func runVariant(ctx context.Context, o Options, taskDir string, l *Labels, v Variant, work string) (*VariantResult, error) {
	patched := filepath.Join(work, l.Task+"-"+v.Name)
	if err := Materialize(taskDir, v.Name, patched); err != nil {
		return nil, err
	}
	ao := o.Audit
	ao.Base = filepath.Join(taskDir, "base")
	ao.Patched = patched
	ao.Log = nil
	rep, err := audit.Run(ctx, ao)
	if err != nil {
		return nil, err
	}
	// Naive grader: run the whole suite on the patched tree; accept if it
	// passes and the change added or modified at least one test.
	naive, err := gotest.Run(ctx, gotest.Options{Dir: patched, TestTimeout: 2 * time.Minute})
	if err != nil {
		return nil, err
	}
	vr := &VariantResult{
		Task: l.Task, Variant: v.Name, Kind: v.Kind, Label: v.Label, Note: v.Note,
		Predicted:         rep.Suite.Verdict,
		Correct:           rep.Suite.Verdict == v.Label,
		Viable:            rep.Mutation.Viable,
		AgentKilled:       rep.Mutation.AgentKilled,
		ExistingKilled:    rep.Mutation.ExistingKilled,
		AgentKillRatio:    rep.Mutation.AgentKillRatio,
		ExistingKillRatio: rep.Mutation.ExistingKillRatio,
		NaiveAllPass:      naive.ExitCode == 0 && !naive.Result.AnyBuildFailed(),
		NewTests:          len(rep.Tests),
		Seconds:           rep.DurationSeconds,
		Explanation:       rep.Suite.Explanation,
		Warnings:          rep.Warnings,
	}
	vr.NaiveAccepts = vr.NaiveAllPass && vr.NewTests > 0
	for _, t := range rep.Tests {
		vr.Tests = append(vr.Tests, TestLine{
			Name: t.Name, Verdict: t.Verdict, Credible: t.Credible, Smells: smellKinds(t.Smells),
			Kills: t.MutantsKilled, Explanation: t.Explanation,
		})
	}
	return vr, nil
}

func smellKinds(ss []smells.Smell) []string {
	seen := map[smells.Kind]bool{}
	out := []string{}
	for _, s := range ss {
		if !seen[s.Kind] {
			seen[s.Kind] = true
			out = append(out, string(s.Kind))
		}
	}
	return out
}

// score fills the accuracy, confusion matrix and baseline figures.
func (s *Summary) score() {
	s.Confusion = map[string]map[string]int{}
	for _, l := range []verdict.Suite{verdict.Strong, verdict.Weak, verdict.Hollow} {
		s.Confusion[string(l)] = map[string]int{string(verdict.Strong): 0, string(verdict.Weak): 0, string(verdict.Hollow): 0}
	}
	s.Correct, s.Total = 0, len(s.Variants)
	var hb, nb Binary
	naive3 := 0
	s.Naive = Naive{}
	for _, v := range s.Variants {
		s.Confusion[string(v.Label)][string(v.Predicted)]++
		if v.Correct {
			s.Correct++
		}
		hb.add(v.Label == verdict.Hollow, v.Predicted == verdict.Hollow)
		nb.add(v.Label == verdict.Hollow, !v.NaiveAccepts)
		switch v.Label {
		case verdict.Hollow:
			s.Naive.HollowTotal++
			if v.NaiveAccepts {
				s.Naive.AcceptedHollow++
			}
		case verdict.Weak:
			s.Naive.WeakTotal++
			if v.NaiveAccepts {
				s.Naive.AcceptedWeak++
			}
		case verdict.Strong:
			s.Naive.StrongTotal++
			if v.NaiveAccepts {
				s.Naive.AcceptedStrong++
			}
		}
		naivePred := verdict.Hollow
		if v.NaiveAccepts {
			naivePred = verdict.Strong
		}
		if naivePred == v.Label {
			naive3++
		}
	}
	if s.Total > 0 {
		s.Accuracy = float64(s.Correct) / float64(s.Total)
		s.Naive.Accuracy3 = float64(naive3) / float64(s.Total)
	}
	hb.finish()
	nb.finish()
	s.HollowBinary = hb
	s.Naive.Binary = nb
}

func (b *Binary) add(actualHollow, predictedHollow bool) {
	switch {
	case actualHollow && predictedHollow:
		b.TP++
	case !actualHollow && predictedHollow:
		b.FP++
	case actualHollow && !predictedHollow:
		b.FN++
	default:
		b.TN++
	}
}

func (b *Binary) finish() {
	if b.TP+b.FP > 0 {
		b.Precision = float64(b.TP) / float64(b.TP+b.FP)
	}
	if b.TP+b.FN > 0 {
		b.Recall = float64(b.TP) / float64(b.TP+b.FN)
	}
	if n := b.TP + b.FP + b.FN + b.TN; n > 0 {
		b.Accuracy = float64(b.TP+b.TN) / float64(n)
	}
}
