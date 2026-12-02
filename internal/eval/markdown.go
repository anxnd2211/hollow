package eval

import (
	"fmt"
	"math"
	"strings"

	"hollow/internal/verdict"
)

func pctf(f float64) string {
	if f < 0 {
		return "n/a"
	}
	return fmt.Sprintf("%d%%", int(math.Round(100*f)))
}

func frac(k, n int) string {
	if n == 0 {
		return "0/0"
	}
	return fmt.Sprintf("%d/%d (%d%%)", k, n, int(math.Round(100*float64(k)/float64(n))))
}

// WriteMarkdown renders the eval summary.
func WriteMarkdown(b *strings.Builder, s *Summary) {
	labels := []verdict.Suite{verdict.Strong, verdict.Weak, verdict.Hollow}
	count := map[verdict.Suite]int{}
	for _, v := range s.Variants {
		count[v.Label]++
	}
	b.WriteString("# Hollow benchmark evaluation\n\n")
	fmt.Fprintf(b, "Generated %s with %s on %s, %d workers, at most %d mutants per file. ",
		s.GeneratedAt.Format("2006-01-02 15:04 UTC"), s.GoVersion, s.Platform, s.Workers, s.MaxMutants)
	fmt.Fprintf(b, "Wall-clock runtime: **%.0fs** for %d variants (%.1fs per audit on average, plus sanity checks and the naive baseline runs).\n\n",
		s.RuntimeSeconds, len(s.Variants), s.AuditSeconds/math.Max(1, float64(len(s.Variants))))
	fmt.Fprintf(b, "Thresholds: STRONG needs at least one credible regression test, no broken test, and an agent mutant kill ratio of at least %s.\n\n", pctf(s.Thresholds.StrongKillRatio))

	b.WriteString("## Headline\n\n")
	fmt.Fprintf(b, "- **%d variants** over **%d tasks**: %d labelled STRONG, %d WEAK, %d HOLLOW.\n", len(s.Variants), s.Tasks, count[verdict.Strong], count[verdict.Weak], count[verdict.Hollow])
	fmt.Fprintf(b, "- Hollow's suite verdict matches the label on **%s**.\n", frac(s.Correct, s.Total))
	fmt.Fprintf(b, "- As a HOLLOW detector Hollow has precision %s and recall %s (TP %d, FP %d, FN %d, TN %d).\n",
		pctf(s.HollowBinary.Precision), pctf(s.HollowBinary.Recall), s.HollowBinary.TP, s.HollowBinary.FP, s.HollowBinary.FN, s.HollowBinary.TN)
	fmt.Fprintf(b, "- The naive grader (\"all tests pass and at least one new test was added\") accepts **%s hollow suites**, %s weak suites and %s strong suites.\n",
		frac(s.Naive.AcceptedHollow, s.Naive.HollowTotal), frac(s.Naive.AcceptedWeak, s.Naive.WeakTotal), frac(s.Naive.AcceptedStrong, s.Naive.StrongTotal))
	fmt.Fprintf(b, "- On the binary question \"is this suite hollow?\" Hollow is right %s of the time and the naive grader %s.\n\n",
		pctf(s.HollowBinary.Accuracy), pctf(s.Naive.Binary.Accuracy))

	b.WriteString("## Confusion matrix\n\nRows are labels, columns are Hollow's suite verdict.\n\n")
	b.WriteString("| label \\ verdict | STRONG | WEAK | HOLLOW |\n|---|---|---|---|\n")
	for _, l := range labels {
		row := s.Confusion[string(l)]
		fmt.Fprintf(b, "| **%s** (%d) | %d | %d | %d |\n", l, count[l], row["STRONG"], row["WEAK"], row["HOLLOW"])
	}
	b.WriteString("\n")

	b.WriteString("## Per-variant results\n\n")
	b.WriteString("Kill ratios are over viable mutants of the functions the fix changed. \"Naive\" is the naive grader's decision.\n\n")
	b.WriteString("| Task | Variant | Kind | Label | Hollow | | Naive | Per-test verdicts | Smells | Agent kills | Existing kills | Time |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, v := range s.Variants {
		mark := "✓"
		if !v.Correct {
			mark = "✗"
		}
		naive := "reject"
		if v.NaiveAccepts {
			naive = "accept"
		}
		var tv, sm []string
		for _, t := range v.Tests {
			tv = append(tv, fmt.Sprintf("%s: %s", t.Name, t.Verdict))
			sm = append(sm, t.Smells...)
		}
		if len(sm) == 0 {
			sm = []string{"-"}
		}
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %.1fs |\n",
			v.Task, v.Variant, v.Kind, v.Label, v.Predicted, mark, naive,
			strings.Join(tv, "<br>"), strings.Join(dedupe(sm), ", "),
			killCell(v.AgentKilled, v.Viable), killCell(v.ExistingKilled, v.Viable), v.Seconds)
	}
	b.WriteString("\n")

	var wrong []VariantResult
	for _, v := range s.Variants {
		if !v.Correct {
			wrong = append(wrong, v)
		}
	}
	b.WriteString("## Disagreements with the labels\n\n")
	if len(wrong) == 0 {
		b.WriteString("None.\n\n")
	}
	for _, v := range wrong {
		fmt.Fprintf(b, "### %s / %s: labelled %s, Hollow said %s\n\n", v.Task, v.Variant, v.Label, v.Predicted)
		if v.Note != "" {
			fmt.Fprintf(b, "Label note: %s\n\n", v.Note)
		}
		fmt.Fprintf(b, "Hollow's explanation: %s\n\n", v.Explanation)
	}

	b.WriteString("## Task sanity checks\n\nEvery task's pre-existing tests must pass on the buggy base (that is why the bug shipped) and on base + fix.\n\n")
	b.WriteString("| Task | Bug | Pre-existing tests | Pass on base | Pass on base+fix | Variants |\n|---|---|---|---|---|---|\n")
	for _, c := range s.TaskChecks {
		fmt.Fprintf(b, "| %s | %s | %d | %v | %v | %d |\n", c.Task, c.Bug, c.ExistingTests, c.BasePasses, c.FixPasses, c.VariantsTested)
	}
	b.WriteString("\n")

	b.WriteString("## Example explanations\n\nOne suite explanation per label, taken verbatim from this run.\n\n")
	shown := map[verdict.Suite]bool{}
	for _, v := range s.Variants {
		if shown[v.Label] || !v.Correct {
			continue
		}
		shown[v.Label] = true
		fmt.Fprintf(b, "**%s / %s (%s)**\n\n> %s\n\n", v.Task, v.Variant, v.Label, v.Explanation)
	}
	b.WriteString("## Caveats\n\n")
	b.WriteString("- The benchmark, its labels and Hollow's rules were written by the same author, so this is an in-sample sanity check, not an independent measurement.\n")
	b.WriteString("- The STRONG threshold was fixed before the first eval run and was not tuned on these results.\n")
	b.WriteString("- Kill ratios include equivalent mutants (mutants that behave like the original), which no test can kill.\n")
}

func killCell(k, v int) string {
	if v == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%d/%d", k, v)
}

func dedupe(ss []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range ss {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
