package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"hollow/internal/smells"
	"hollow/internal/verdict"
)

func sampleReport() *Report {
	return &Report{
		Tool: "hollow", Base: "/b", Patched: "/p", Module: "example.com/p", DurationSeconds: 1.5,
		Thresholds: verdict.DefaultThresholds(),
		Suite:      Suite{Verdict: verdict.Weak, Explanation: "Suite verdict WEAK: because.", CredibleTests: []string{"TestA"}},
		Tests: []Test{{
			Name: "TestA", File: "a_test.go", Line: 3, Verdict: verdict.RegressionOK, Credible: true,
			Base: Run{Status: verdict.StatusFail, Failure: "a_test.go:5: got 1"}, Patched: Run{Status: verdict.StatusPass},
			Smells:      []smells.Smell{{Kind: smells.DiscardedError, Line: 4, Detail: "error discarded"}},
			Explanation: "TestA (a_test.go:3) is a working regression test.", MutantsKilled: 1,
		}},
		Mutation: Mutation{Enabled: true, Scope: "func", Sites: 2, Generated: 2, Viable: 2, AgentKilled: 1, AgentKillRatio: 0.5, ExistingKillRatio: 0, Mutants: []Mutant{
			{ID: 1, File: "a.go", Line: 7, Func: "F", Operator: "conditional-boundary", Original: "a < b", Replacement: "a <= b", Viable: true, KilledByAgent: []string{"TestA"}},
			{ID: 2, File: "a.go", Line: 9, Func: "F", Operator: "logical-operator", Original: "a || b", Replacement: "a && b", Viable: true},
		}},
		Change:   Change{FixSite: "a.go:7 in F"},
		Warnings: []string{"something to know"},
	}
}

func TestRenderers(t *testing.T) {
	r := sampleReport()
	var txt, md, js bytes.Buffer
	if err := Text(&txt, r); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SUITE: WEAK", "REGRESSION_OK", "TestA", "DISCARDED_ERROR", "1/2 (50%)", "a.go:9  `a || b` → `a && b`", "warning: something to know"} {
		if !strings.Contains(txt.String(), want) {
			t.Errorf("text lacks %q:\n%s", want, txt.String())
		}
	}
	if err := Markdown(&md, r); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Suite verdict: **WEAK**", "| `TestA` (a_test.go:3) | REGRESSION_OK |", "`a \\|\\| b` → `a && b` | survived", "**DISCARDED_ERROR** (line 4)"} {
		if !strings.Contains(md.String(), want) {
			t.Errorf("markdown lacks %q:\n%s", want, md.String())
		}
	}
	if err := JSON(&js, r); err != nil {
		t.Fatal(err)
	}
	var back Report
	if err := json.Unmarshal(js.Bytes(), &back); err != nil {
		t.Fatal(err)
	}
	if back.Suite.Verdict != verdict.Weak || len(back.Mutation.Mutants) != 2 || back.Tests[0].Smells[0].Kind != smells.DiscardedError {
		t.Errorf("JSON round trip lost data: %+v", back)
	}
}

func TestWrap(t *testing.T) {
	got := wrap("one two three four", 10, "  ")
	if got != "  one two\n  three\n  four" {
		t.Errorf("wrap = %q", got)
	}
}
