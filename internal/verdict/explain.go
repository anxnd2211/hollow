package verdict

import (
	"fmt"
	"math"
	"strings"

	"hollow/internal/smells"
)

// TestStory is everything the explanation for one test may mention.
type TestStory struct {
	Name     string
	File     string
	Line     int
	Verdict  Test
	Credible bool

	BaseFailure        string   // first failure message on the buggy base
	BaseFailedSubtests []string // subtests that failed on base
	Subtests           int      // subtests seen on base
	PatchedFailure     string   // first failure message on the patched tree
	CompileError       string   // first compiler error (base for NEEDS_NEW_API, patched for BROKEN)
	SkippedAtRuntime   bool

	Smells    []smells.Smell
	Hollowing bool

	MutationRan bool
	Kills       int
	Viable      int
	Missed      []string // descriptions of viable mutants this test lets through

	FixSite    string // e.g. "pager.go:33 in Paginate (`end = len(items)`)"
	FixCovered *bool  // whether the test executes any fixed line (nil = unknown)
}

// SuiteStory is everything the suite explanation may mention.
type SuiteStory struct {
	Verdict        Suite
	Tests          []TestStory
	MutationRan    bool
	Viable         int
	AgentKilled    int
	ExistingKilled int
	ExistingTests  int
	Survivors      []string
	Thresholds     Thresholds
	FixSite        string
}

func pct(k, v int) string {
	if v == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%d%%", int(math.Round(100*float64(k)/float64(v))))
}

func quote(s string) string { return "“" + strings.TrimSpace(s) + "”" }

func list(items []string, max int) string {
	if len(items) > max {
		items = items[:max]
	}
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

func (s TestStory) loc() string { return fmt.Sprintf("%s (%s:%d)", s.Name, s.File, s.Line) }

func (s TestStory) mutationSentence() string {
	if !s.MutationRan {
		return ""
	}
	if s.Viable == 0 {
		return "No viable mutants could be generated for the changed code, so there is no mutation evidence either way."
	}
	out := fmt.Sprintf("Against the %d viable mutants of the changed code it kills %d (%s)", s.Viable, s.Kills, pct(s.Kills, s.Viable))
	switch {
	case s.Kills == s.Viable:
		out += ", every one of them."
	case len(s.Missed) > 0:
		out += "; it would miss, for example, " + list(s.Missed, 2) + "."
	default:
		out += "."
	}
	return out
}

func smellDetails(ss []smells.Smell, onlyHollowing bool) []string {
	var out []string
	for _, s := range ss {
		if onlyHollowing && (s.Kind == smells.DiscardedError) {
			continue
		}
		out = append(out, s.Detail)
	}
	return out
}

func hasSmell(ss []smells.Smell, k smells.Kind) (smells.Smell, bool) {
	for _, s := range ss {
		if s.Kind == k {
			return s, true
		}
	}
	return smells.Smell{}, false
}

// ExplainTest writes the one-paragraph explanation for a test verdict.
func ExplainTest(s TestStory) string {
	var b strings.Builder
	fix := s.FixSite
	if fix == "" {
		fix = "the changed code"
	}
	switch s.Verdict {
	case RegressionOK:
		fmt.Fprintf(&b, "%s is a working regression test: it fails on the buggy base code", s.loc())
		if len(s.BaseFailedSubtests) > 0 && s.Subtests > 0 {
			fmt.Fprintf(&b, " (%d of %d subtests fail there, e.g. %s)", len(s.BaseFailedSubtests), s.Subtests, s.BaseFailedSubtests[0])
		}
		if s.BaseFailure != "" {
			fmt.Fprintf(&b, " with %s", quote(s.BaseFailure))
		}
		b.WriteString(" and passes once the fix is applied. ")
		if _, ok := hasSmell(s.Smells, smells.NoAssertion); ok {
			b.WriteString("It has no assertion of its own: it catches this bug only because the buggy code crashes, and it checks nothing about the values the fixed code returns. ")
		} else if extra := smellDetails(s.Smells, false); len(extra) > 0 {
			fmt.Fprintf(&b, "Hollow still flags: %s. ", strings.Join(extra, "; "))
		}
		b.WriteString(s.mutationSentence())

	case HollowForBug:
		if sk, ok := hasSmell(s.Smells, smells.Skipped); ok {
			fmt.Fprintf(&b, "%s cannot catch the bug fixed at %s: %s. A skipped test reports success on the buggy code and on the fix alike.", s.loc(), fix, sk.Detail)
			break
		}
		if s.SkippedAtRuntime {
			fmt.Fprintf(&b, "%s is skipped when it runs, so it reports success on the buggy code and on the fix alike and cannot catch the bug fixed at %s.", s.loc(), fix)
			break
		}
		fmt.Fprintf(&b, "%s passes on the buggy base code as well as on the fix, so it does not detect the bug fixed at %s. ", s.loc(), fix)
		if why := smellDetails(s.Smells, true); len(why) > 0 {
			fmt.Fprintf(&b, "The reason is visible in the test itself: %s. ", strings.Join(why, "; "))
		} else if s.FixCovered != nil && !*s.FixCovered {
			b.WriteString("It never executes the fixed line, so it only exercises behaviour the bug did not affect (a happy-path test). ")
		} else if s.FixCovered != nil && *s.FixCovered {
			b.WriteString("It does execute the fixed line, but none of its assertions checks the value the fix changed. ")
		} else {
			b.WriteString("It only exercises inputs on which the buggy and fixed code agree. ")
		}
		if d, ok := hasSmell(s.Smells, smells.DiscardedError); ok {
			fmt.Fprintf(&b, "Also, %s. ", d.Detail)
		}
		b.WriteString(s.mutationSentence())

	case Broken:
		if s.CompileError != "" {
			fmt.Fprintf(&b, "%s does not compile against the agent's own patched code (%s). ", s.loc(), s.CompileError)
		} else if s.PatchedFailure != "" {
			fmt.Fprintf(&b, "%s fails on the agent's own patched code with %s. ", s.loc(), quote(s.PatchedFailure))
		} else {
			fmt.Fprintf(&b, "%s does not pass on the agent's own patched code. ", s.loc())
		}
		b.WriteString("A test that fails against the fix either asserts the wrong behaviour or shows the fix is incomplete, so it cannot count as a regression test for the bug fixed at " + fix + ".")

	case NeedsNewAPI:
		fmt.Fprintf(&b, "%s does not compile against the base code because it uses API the fix introduced", s.loc())
		if s.CompileError != "" {
			fmt.Fprintf(&b, " (%s)", s.CompileError)
		}
		b.WriteString(", so Hollow cannot run it on the buggy code directly. ")
		switch {
		case s.Credible:
			b.WriteString("It passes on the fix and static analysis finds nothing hollow in it")
			if s.MutationRan && s.Viable > 0 {
				fmt.Fprintf(&b, ", and it kills %d of %d viable mutants of the changed code (%s)", s.Kills, s.Viable, pct(s.Kills, s.Viable))
			}
			b.WriteString(", so Hollow counts it as a credible regression test.")
			if len(s.Missed) > 0 && s.Kills < s.Viable {
				fmt.Fprintf(&b, " It would still miss, for example, %s.", list(s.Missed, 2))
			}
		case s.Hollowing:
			fmt.Fprintf(&b, "Static analysis shows it could not catch the bug anyway: %s. ", strings.Join(smellDetails(s.Smells, true), "; "))
			b.WriteString(s.mutationSentence())
		default:
			fmt.Fprintf(&b, "It kills none of the %d viable mutants of the changed code, so there is no evidence that it checks the fixed behaviour.", s.Viable)
		}
	}
	return strings.TrimSpace(b.String())
}

func (s SuiteStory) mutationClause() string {
	if !s.MutationRan {
		return "mutation testing was disabled"
	}
	if s.Viable == 0 {
		return "no viable mutants could be generated for the changed code"
	}
	out := fmt.Sprintf("the agent's tests kill %d of %d viable mutants of the changed code (%s)", s.AgentKilled, s.Viable, pct(s.AgentKilled, s.Viable))
	if s.ExistingTests > 0 {
		out += fmt.Sprintf(", against %d of %d (%s) for the repository's %d pre-existing tests", s.ExistingKilled, s.Viable, pct(s.ExistingKilled, s.Viable), s.ExistingTests)
	}
	return out
}

func oneLiner(t TestStory) string {
	switch t.Verdict {
	case Broken:
		return t.Name + " fails on the agent's own fix"
	case NeedsNewAPI:
		if t.Hollowing {
			if _, ok := hasSmell(t.Smells, smells.OracleMirror); ok {
				return t.Name + " only compiles against the fix and derives its expected value from the code under test"
			}
			return t.Name + " only compiles against the fix and its assertions are hollow"
		}
		return t.Name + " only compiles against the fix and kills no mutant of the changed code"
	}
	if t.SkippedAtRuntime {
		return t.Name + " is skipped when it runs"
	}
	for _, k := range []smells.Kind{smells.Skipped, smells.NoAssertion, smells.LogOnly, smells.OracleMirror, smells.Tautology, smells.NoChangedCall} {
		if _, ok := hasSmell(t.Smells, k); ok {
			switch k {
			case smells.Skipped:
				return t.Name + " is skipped unconditionally"
			case smells.NoAssertion:
				return t.Name + " has no assertion"
			case smells.LogOnly:
				return t.Name + " only logs"
			case smells.OracleMirror:
				return t.Name + " computes its expected value with the code under test"
			case smells.Tautology:
				return t.Name + " compares values that cannot differ"
			case smells.NoChangedCall:
				return t.Name + " never calls the changed code"
			}
		}
	}
	if t.FixCovered != nil && !*t.FixCovered {
		return t.Name + " passes on the buggy code and never executes the fixed line"
	}
	return t.Name + " passes on the buggy code"
}

// ExplainSuite writes the one-paragraph explanation for the suite verdict.
func ExplainSuite(s SuiteStory) string {
	var b strings.Builder
	fix := s.FixSite
	if fix == "" {
		fix = "the changed code"
	}
	var credible []string
	broken, newAPI := 0, 0
	for _, t := range s.Tests {
		if t.Credible {
			credible = append(credible, t.Name)
			if t.Verdict == NeedsNewAPI {
				newAPI++
			}
		}
		if t.Verdict == Broken {
			broken++
		}
	}
	// subject names the credible tests; one picks singular verb forms.
	subject, one := "", len(credible) == 1
	switch {
	case len(s.Tests) == 1:
		subject = "the agent's only test, " + list(credible, 1) + ","
	case len(credible) == 2 && len(s.Tests) == 2:
		subject = "both of the agent's tests (" + list(credible, 2) + ")"
	case len(credible) == len(s.Tests):
		subject = fmt.Sprintf("all %d of the agent's tests (%s)", len(s.Tests), list(credible, 3))
	default:
		subject = fmt.Sprintf("%d of the agent's %d tests (%s)", len(credible), len(s.Tests), list(credible, 3))
	}
	verb := func(plural, singular string) string {
		if one {
			return singular
		}
		return plural
	}
	threshold := fmt.Sprintf("%d%%", int(math.Round(100*s.Thresholds.StrongKillRatio)))
	switch s.Verdict {
	case Hollow:
		switch len(s.Tests) {
		case 0:
			fmt.Fprintf(&b, "Suite verdict HOLLOW: the change adds or modifies no test functions, so nothing in it would catch a regression of the bug fixed at %s.", fix)
		case 1:
			fmt.Fprintf(&b, "Suite verdict HOLLOW: the agent's only test is not a credible regression test for the bug fixed at %s: %s. ", fix, oneLiner(s.Tests[0]))
		default:
			fmt.Fprintf(&b, "Suite verdict HOLLOW: none of the agent's %d tests is a credible regression test for the bug fixed at %s. ", len(s.Tests), fix)
			var parts []string
			for _, t := range s.Tests {
				parts = append(parts, oneLiner(t))
			}
			b.WriteString(capitalise(list(parts, 4)) + ". ")
		}
		if len(s.Tests) > 0 {
			b.WriteString("A grader that only checks that the tests pass and that a new test was added would accept this change.")
		}
	case Weak:
		fmt.Fprintf(&b, "Suite verdict WEAK: %s %s the bug fixed at %s", subject, verb("catch", "catches"), fix)
		if broken > 0 {
			fmt.Fprintf(&b, ", but %d agent test(s) fail on the agent's own fix", broken)
			if s.MutationRan && s.Viable > 0 {
				b.WriteString("; " + s.mutationClause())
			}
			b.WriteString(".")
		} else {
			fmt.Fprintf(&b, ", but %s, below the %s needed for STRONG.", s.mutationClause(), threshold)
		}
		if len(s.Survivors) > 0 {
			fmt.Fprintf(&b, " Mutants that survive the agent's tests include %s, so a regression at those spots would get past them.", list(s.Survivors, 3))
		}
	case Strong:
		how := verb("fail on the buggy code and pass on the fix", "fails on the buggy code and passes on the fix")
		switch {
		case newAPI > 0 && newAPI == len(credible):
			how = verb("use API introduced by the fix, so they cannot run on the buggy code, but they pass on the fix and look sound under static analysis",
				"uses API introduced by the fix, so it cannot run on the buggy code, but it passes on the fix and looks sound under static analysis")
		case newAPI > 0:
			how = "either fail on the buggy code or, where they need the fix's new API, look sound under static analysis, and they pass on the fix"
		}
		fmt.Fprintf(&b, "Suite verdict STRONG: %s %s for the bug fixed at %s, and %s", subject, how, fix, s.mutationClause())
		if s.MutationRan && s.Viable > 0 {
			fmt.Fprintf(&b, ", meeting the %s threshold.", threshold)
		} else {
			b.WriteString(".")
		}
		if len(s.Survivors) > 0 {
			fmt.Fprintf(&b, " Surviving mutants worth a look (some may be equivalent to the original code): %s.", list(s.Survivors, 3))
		}
	}
	return strings.TrimSpace(b.String())
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
