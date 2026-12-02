// Package verdict turns the raw evidence (fail-before/pass-after runs,
// static smells, mutation kills) into per-test and per-suite verdicts with
// documented thresholds, and writes the plain-English explanation for each.
package verdict

// Test is the per-test verdict.
type Test string

const (
	// RegressionOK: fails on the buggy base, passes on the fix.
	RegressionOK Test = "REGRESSION_OK"
	// HollowForBug: passes (or is skipped) on the buggy base, so it cannot
	// detect the bug.
	HollowForBug Test = "HOLLOW_FOR_BUG"
	// Broken: fails, or does not compile, on the agent's own patched tree.
	Broken Test = "BROKEN"
	// NeedsNewAPI: does not compile against base because it uses API the
	// fix introduced, so fail-before cannot be measured directly.
	NeedsNewAPI Test = "NEEDS_NEW_API"
)

// Suite is the verdict on all agent-written tests together.
type Suite string

const (
	Strong Suite = "STRONG"
	Weak   Suite = "WEAK"
	Hollow Suite = "HOLLOW"
)

// Thresholds are the documented cut-offs. They were fixed before the
// benchmark was run (see docs/DESIGN.md) and are flags on the CLI.
type Thresholds struct {
	// StrongKillRatio is the minimum fraction of viable mutants of the
	// changed code that the agent's tests must kill for STRONG.
	StrongKillRatio float64 `json:"strong_kill_ratio"`
}

// DefaultThresholds returns the thresholds used throughout the README and
// the benchmark.
func DefaultThresholds() Thresholds { return Thresholds{StrongKillRatio: 0.60} }

// RunStatus is how one test fared in one tree.
type RunStatus string

const (
	StatusPass       RunStatus = "pass"
	StatusFail       RunStatus = "fail"
	StatusSkip       RunStatus = "skip"
	StatusBuildError RunStatus = "build_error"
	StatusNoResult   RunStatus = "no_result"
)

// Classify maps the base and patched outcomes of a test to its verdict.
//
//	patched fail / build error / no result -> BROKEN
//	patched skip                           -> HOLLOW_FOR_BUG (it never runs)
//	base build error                       -> NEEDS_NEW_API
//	base fail or no result (crash)         -> REGRESSION_OK
//	base pass or skip                      -> HOLLOW_FOR_BUG
func Classify(base, patched RunStatus) Test {
	switch patched {
	case StatusFail, StatusBuildError, StatusNoResult:
		return Broken
	case StatusSkip:
		return HollowForBug
	}
	switch base {
	case StatusBuildError:
		return NeedsNewAPI
	case StatusFail, StatusNoResult:
		return RegressionOK
	}
	return HollowForBug
}

// Evidence is what credibility is decided from.
type Evidence struct {
	Verdict     Test
	Hollowing   bool // static smells alone make the test hollow
	Kills       int  // viable mutants this test kills
	Viable      int  // viable mutants of the changed code
	MutationRan bool
}

// Credible reports whether a test counts as a real regression test.
//
// REGRESSION_OK tests are credible: they demonstrably fail on the bug.
// NEEDS_NEW_API tests cannot be run on the bug, so they are credible only if
// static analysis finds nothing hollow about them and, when mutants exist,
// they kill at least one. Everything else is not credible.
func Credible(e Evidence) bool {
	switch e.Verdict {
	case RegressionOK:
		return true
	case NeedsNewAPI:
		if e.Hollowing {
			return false
		}
		if e.MutationRan && e.Viable > 0 && e.Kills == 0 {
			return false
		}
		return true
	}
	return false
}

// SuiteInput summarises the tests for the suite decision.
type SuiteInput struct {
	Tests       int
	Credible    int
	Broken      int
	MutationRan bool
	Viable      int
	AgentKilled int
}

// KillRatio returns killed/viable, or -1 when there is nothing to divide.
func KillRatio(killed, viable int) float64 {
	if viable <= 0 {
		return -1
	}
	return float64(killed) / float64(viable)
}

// DecideSuite applies the suite thresholds:
//
//	HOLLOW  no credible regression test (or no agent tests at all)
//	WEAK    at least one credible test, but the agent's tests kill fewer
//	        than StrongKillRatio of the viable mutants, or some agent test is
//	        BROKEN
//	STRONG  at least one credible test, no BROKEN test, and a kill ratio of
//	        at least StrongKillRatio (or no viable mutants to measure)
func DecideSuite(in SuiteInput, th Thresholds) Suite {
	if in.Tests == 0 || in.Credible == 0 {
		return Hollow
	}
	if in.Broken > 0 {
		return Weak
	}
	if in.MutationRan && in.Viable > 0 && KillRatio(in.AgentKilled, in.Viable) < th.StrongKillRatio {
		return Weak
	}
	return Strong
}
