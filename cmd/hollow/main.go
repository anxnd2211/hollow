// Command hollow audits the regression tests a coding agent wrote for a Go
// bug fix: do they fail on the buggy code, pass on the fix, kill mutants of
// the changed code, and avoid the usual hollow-test patterns?
//
//	hollow audit --base <dir> --patched <dir> [--json] [--md report.md]
//	hollow eval [--out results] bench/
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"time"

	"hollow/internal/audit"
	"hollow/internal/eval"
	"hollow/internal/report"
	"hollow/internal/verdict"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func usage(w io.Writer) {
	fmt.Fprint(w, `hollow — audit the tests a coding agent wrote for a Go bug fix

Usage:
  hollow audit --base DIR --patched DIR [flags]   audit one change
  hollow eval [flags] BENCH_DIR                   run the labelled benchmark
  hollow version

Run "hollow audit -h" or "hollow eval -h" for flags.
`)
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch args[0] {
	case "audit":
		return cmdAudit(ctx, args[1:], stdout, stderr)
	case "eval":
		return cmdEval(ctx, args[1:], stdout, stderr)
	case "version", "--version", "-version":
		fmt.Fprintf(stdout, "hollow %s (%s)\n", version, runtime.Version())
		return 0
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	}
	fmt.Fprintf(stderr, "hollow: unknown command %q\n\n", args[0])
	usage(stderr)
	return 2
}

// parseInterspersed lets positional arguments appear before or after flags.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

type commonFlags struct {
	workers       int
	maxMutants    int
	scope         string
	timeout       time.Duration
	mutantTimeout time.Duration
	strong        float64
	noMutation    bool
	noCoverage    bool
	quiet         bool
}

func (c *commonFlags) register(fs *flag.FlagSet) {
	fs.IntVar(&c.workers, "workers", min(8, runtime.NumCPU()), "parallel go test processes")
	fs.IntVar(&c.maxMutants, "max-mutants-per-file", 40, "cap on mutants per changed file (0 = no cap)")
	fs.StringVar(&c.scope, "scope", "func", `mutation scope: "func" (changed functions) or "file" (all functions in changed files)`)
	fs.DurationVar(&c.timeout, "timeout", 2*time.Minute, "go test -timeout for the fail-before/pass-after runs")
	fs.DurationVar(&c.mutantTimeout, "mutant-timeout", 0, "go test -timeout per mutant (0 = 10x the unmutated run, clamped to 10s..2m)")
	fs.Float64Var(&c.strong, "strong-threshold", verdict.DefaultThresholds().StrongKillRatio, "minimum mutant kill ratio for a STRONG suite")
	fs.BoolVar(&c.noMutation, "no-mutation", false, "skip mutation testing")
	fs.BoolVar(&c.noCoverage, "no-coverage", false, "skip per-test coverage of the fixed lines")
	fs.BoolVar(&c.quiet, "q", false, "no progress output on stderr")
}

func (c *commonFlags) options(stderr io.Writer) (audit.Options, error) {
	if c.scope != "func" && c.scope != "file" {
		return audit.Options{}, fmt.Errorf("--scope must be func or file, not %q", c.scope)
	}
	if c.strong <= 0 || c.strong > 1 {
		return audit.Options{}, fmt.Errorf("--strong-threshold must be in (0, 1]")
	}
	o := audit.Options{
		Workers:           c.workers,
		MaxMutantsPerFile: c.maxMutants,
		Scope:             c.scope,
		TestTimeout:       c.timeout,
		MutantTimeout:     c.mutantTimeout,
		NoMutation:        c.noMutation,
		NoCoverage:        c.noCoverage,
		Thresholds:        verdict.Thresholds{StrongKillRatio: c.strong},
	}
	if !c.quiet {
		o.Log = stderr
	}
	return o, nil
}

func cmdAudit(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var c commonFlags
	c.register(fs)
	base := fs.String("base", "", "module tree before the agent's change (buggy)")
	patched := fs.String("patched", "", "module tree after the agent's change")
	asJSON := fs.Bool("json", false, "print the report as JSON instead of text")
	md := fs.String("md", "", "also write a Markdown report to this file")
	failOn := fs.String("fail-on", "", `exit 3 when the suite verdict is at or below this level: "hollow" or "weak"`)
	keep := fs.Bool("keep", false, "keep the scratch directory (printed on stderr)")
	if _, err := parseInterspersed(fs, args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *base == "" || *patched == "" {
		fmt.Fprintln(stderr, "hollow audit: --base and --patched are required")
		return 2
	}
	o, err := c.options(stderr)
	if err != nil {
		fmt.Fprintln(stderr, "hollow audit:", err)
		return 2
	}
	o.Base, o.Patched, o.KeepWork = *base, *patched, *keep
	rep, err := audit.Run(ctx, o)
	if err != nil {
		fmt.Fprintln(stderr, "hollow audit:", err)
		return 1
	}
	if *asJSON {
		err = report.JSON(stdout, rep)
	} else {
		err = report.Text(stdout, rep)
	}
	if err != nil {
		fmt.Fprintln(stderr, "hollow audit:", err)
		return 1
	}
	if *md != "" {
		f, err := os.Create(*md)
		if err == nil {
			err = report.Markdown(f, rep)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			fmt.Fprintln(stderr, "hollow audit:", err)
			return 1
		}
	}
	switch strings.ToLower(*failOn) {
	case "":
	case "hollow":
		if rep.Suite.Verdict == verdict.Hollow {
			return 3
		}
	case "weak":
		if rep.Suite.Verdict != verdict.Strong {
			return 3
		}
	default:
		fmt.Fprintf(stderr, "hollow audit: --fail-on must be hollow or weak\n")
		return 2
	}
	return 0
}

func cmdEval(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var c commonFlags
	c.register(fs)
	out := fs.String("out", "results", "directory for eval.md and eval.json")
	task := fs.String("task", "", "only run tasks whose name contains this string")
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintln(stderr, "hollow eval: exactly one BENCH_DIR argument is required")
		return 2
	}
	o, err := c.options(stderr)
	if err != nil {
		fmt.Fprintln(stderr, "hollow eval:", err)
		return 2
	}
	sum, err := eval.Run(ctx, eval.Options{BenchDir: pos[0], OutDir: *out, Audit: o, Task: *task, Log: o.Log})
	if err != nil {
		fmt.Fprintln(stderr, "hollow eval:", err)
		return 1
	}
	fmt.Fprintf(stdout, "%d variants, %d tasks: accuracy %d/%d (%.1f%%); naive baseline accepts %d/%d hollow suites; %.0fs\n",
		len(sum.Variants), sum.Tasks, sum.Correct, sum.Total, 100*sum.Accuracy, sum.Naive.AcceptedHollow, sum.Naive.HollowTotal, sum.RuntimeSeconds)
	fmt.Fprintf(stdout, "wrote %s and %s\n", sum.MarkdownPath, sum.JSONPath)
	return 0
}
