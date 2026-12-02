package verdict

import (
	"strings"
	"testing"

	"hollow/internal/smells"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		base, patched RunStatus
		want          Test
	}{
		{StatusFail, StatusPass, RegressionOK},
		{StatusNoResult, StatusPass, RegressionOK},
		{StatusPass, StatusPass, HollowForBug},
		{StatusSkip, StatusPass, HollowForBug},
		{StatusPass, StatusSkip, HollowForBug},
		{StatusBuildError, StatusPass, NeedsNewAPI},
		{StatusFail, StatusFail, Broken},
		{StatusPass, StatusFail, Broken},
		{StatusBuildError, StatusBuildError, Broken},
		{StatusFail, StatusNoResult, Broken},
	}
	for _, c := range cases {
		if got := Classify(c.base, c.patched); got != c.want {
			t.Errorf("Classify(%s, %s) = %s, want %s", c.base, c.patched, got, c.want)
		}
	}
}

func TestCredible(t *testing.T) {
	cases := []struct {
		name string
		e    Evidence
		want bool
	}{
		{"regression ok", Evidence{Verdict: RegressionOK, Hollowing: true}, true},
		{"hollow for bug", Evidence{Verdict: HollowForBug}, false},
		{"broken", Evidence{Verdict: Broken}, false},
		{"new api clean with kills", Evidence{Verdict: NeedsNewAPI, Kills: 2, Viable: 5, MutationRan: true}, true},
		{"new api hollow", Evidence{Verdict: NeedsNewAPI, Hollowing: true, Kills: 2, Viable: 5, MutationRan: true}, false},
		{"new api kills nothing", Evidence{Verdict: NeedsNewAPI, Kills: 0, Viable: 5, MutationRan: true}, false},
		{"new api without mutation evidence", Evidence{Verdict: NeedsNewAPI}, true},
	}
	for _, c := range cases {
		if got := Credible(c.e); got != c.want {
			t.Errorf("%s: Credible = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDecideSuiteThresholds(t *testing.T) {
	th := DefaultThresholds()
	if th.StrongKillRatio != 0.60 {
		t.Fatalf("default threshold changed to %v; update README and DESIGN", th.StrongKillRatio)
	}
	cases := []struct {
		name string
		in   SuiteInput
		want Suite
	}{
		{"no tests", SuiteInput{}, Hollow},
		{"no credible", SuiteInput{Tests: 2, MutationRan: true, Viable: 10, AgentKilled: 9}, Hollow},
		{"exactly at threshold", SuiteInput{Tests: 1, Credible: 1, MutationRan: true, Viable: 10, AgentKilled: 6}, Strong},
		{"just below threshold", SuiteInput{Tests: 1, Credible: 1, MutationRan: true, Viable: 10, AgentKilled: 5}, Weak},
		{"zero kills", SuiteInput{Tests: 1, Credible: 1, MutationRan: true, Viable: 10}, Weak},
		{"broken caps at weak", SuiteInput{Tests: 2, Credible: 1, Broken: 1, MutationRan: true, Viable: 10, AgentKilled: 10}, Weak},
		{"no viable mutants", SuiteInput{Tests: 1, Credible: 1, MutationRan: true}, Strong},
		{"mutation disabled", SuiteInput{Tests: 1, Credible: 1}, Strong},
	}
	for _, c := range cases {
		if got := DecideSuite(c.in, th); got != c.want {
			t.Errorf("%s: DecideSuite = %s, want %s", c.name, got, c.want)
		}
	}
	if KillRatio(1, 0) != -1 || KillRatio(3, 4) != 0.75 {
		t.Error("KillRatio")
	}
}

func TestExplainTestNamesTestLineAndMutant(t *testing.T) {
	covered := false
	s := TestStory{
		Name: "TestPage", File: "pager_test.go", Line: 12, Verdict: HollowForBug,
		MutationRan: true, Kills: 1, Viable: 4,
		Missed:     []string{"`a < b` → `a <= b` (pager.go:9)"},
		FixSite:    "pager.go:33 in Paginate (`end = len(items)`)",
		FixCovered: &covered,
	}
	got := ExplainTest(s)
	for _, want := range []string{"TestPage (pager_test.go:12)", "passes on the buggy base code", "pager.go:33", "never executes the fixed line", "kills 1 (25%)", "`a < b` → `a <= b`"} {
		if !strings.Contains(got, want) {
			t.Errorf("explanation lacks %q:\n%s", want, got)
		}
	}
	s.Smells = []smells.Smell{{Kind: smells.OracleMirror, Line: 20, Detail: "the comparison at line 20 mirrors Paginate"}}
	if got := ExplainTest(s); !strings.Contains(got, "visible in the test itself: the comparison at line 20") {
		t.Errorf("smell detail missing:\n%s", got)
	}
	s.Smells = []smells.Smell{{Kind: smells.Skipped, Line: 13, Detail: "`t.Skip()` at line 13 skips the test"}}
	if got := ExplainTest(s); !strings.Contains(got, "cannot catch the bug") || !strings.Contains(got, "line 13") {
		t.Errorf("skip explanation:\n%s", got)
	}
}

func TestExplainEveryVerdict(t *testing.T) {
	for _, v := range []Test{RegressionOK, HollowForBug, Broken, NeedsNewAPI} {
		got := ExplainTest(TestStory{Name: "TestA", File: "a_test.go", Line: 3, Verdict: v, BaseFailure: "a_test.go:5: got 1 want 2",
			PatchedFailure: "a_test.go:5: boom", CompileError: "a_test.go:4: undefined: New", MutationRan: true, Viable: 3, Kills: 3, Credible: v == NeedsNewAPI})
		if !strings.HasPrefix(got, "TestA (a_test.go:3)") || strings.Contains(got, "%!") {
			t.Errorf("%s: %s", v, got)
		}
	}
	for _, v := range []Suite{Strong, Weak, Hollow} {
		got := ExplainSuite(SuiteStory{Verdict: v, Thresholds: DefaultThresholds(), MutationRan: true, Viable: 10, AgentKilled: 4,
			Tests: []TestStory{{Name: "TestA", Verdict: RegressionOK, Credible: v != Hollow}}, Survivors: []string{"m1", "m2"}})
		if !strings.HasPrefix(got, "Suite verdict "+string(v)) || strings.Contains(got, "%!") {
			t.Errorf("%s: %s", v, got)
		}
	}
	if got := ExplainSuite(SuiteStory{Verdict: Hollow}); !strings.Contains(got, "adds or modifies no test functions") {
		t.Errorf("empty suite: %s", got)
	}
}
