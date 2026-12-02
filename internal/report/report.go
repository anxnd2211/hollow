// Package report defines Hollow's audit report and renders it as text,
// Markdown or JSON.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"hollow/internal/smells"
	"hollow/internal/verdict"
)

// Report is the full result of one audit.
type Report struct {
	Tool            string             `json:"tool"`
	Base            string             `json:"base"`
	Patched         string             `json:"patched"`
	Module          string             `json:"module"`
	DurationSeconds float64            `json:"duration_seconds"`
	Thresholds      verdict.Thresholds `json:"thresholds"`
	Suite           Suite              `json:"suite"`
	Tests           []Test             `json:"tests"`
	Mutation        Mutation           `json:"mutation"`
	Change          Change             `json:"change"`
	Warnings        []string           `json:"warnings,omitempty"`
}

// Suite is the suite-level verdict.
type Suite struct {
	Verdict       verdict.Suite `json:"verdict"`
	Explanation   string        `json:"explanation"`
	CredibleTests []string      `json:"credible_tests"`
}

// Run is one test's outcome in one tree.
type Run struct {
	Status         verdict.RunStatus `json:"status"`
	Failure        string            `json:"failure,omitempty"`
	FailedSubtests []string          `json:"failed_subtests,omitempty"`
	Subtests       int               `json:"subtests,omitempty"`
	CompileError   string            `json:"compile_error,omitempty"`
	Isolated       bool              `json:"isolated,omitempty"` // re-run on its own after a crash or compile error in a sibling
}

// Test is the verdict on one agent-written test function.
type Test struct {
	Name          string         `json:"name"`
	Package       string         `json:"package"`
	File          string         `json:"file"`
	Line          int            `json:"line"`
	Kind          string         `json:"kind"` // added or modified
	Verdict       verdict.Test   `json:"verdict"`
	Credible      bool           `json:"credible"`
	Base          Run            `json:"base"`
	Patched       Run            `json:"patched"`
	Smells        []smells.Smell `json:"smells"`
	Hollowing     bool           `json:"hollowing"`
	Assertions    int            `json:"assertions"`
	CallsChanged  []string       `json:"calls_changed"`
	MutantsKilled int            `json:"mutants_killed"`
	FixCovered    *bool          `json:"fix_covered,omitempty"`
	Explanation   string         `json:"explanation"`
}

// Mutant is one mutant's outcome.
type Mutant struct {
	ID             int      `json:"id"`
	File           string   `json:"file"`
	Line           int      `json:"line"`
	Func           string   `json:"func"`
	Operator       string   `json:"operator"`
	Original       string   `json:"original"`
	Replacement    string   `json:"replacement"`
	Viable         bool     `json:"viable"`
	KilledByAgent  []string `json:"killed_by_agent,omitempty"`
	KilledExisting bool     `json:"killed_by_existing"`
	TimedOut       bool     `json:"timed_out,omitempty"`
	Note           string   `json:"note,omitempty"`
}

// Mutation summarises the mutation run.
type Mutation struct {
	Enabled           bool     `json:"enabled"`
	Scope             string   `json:"scope"`
	Sites             int      `json:"sites"`
	Generated         int      `json:"generated"`
	Viable            int      `json:"viable"`
	Unviable          int      `json:"unviable"`
	AgentKilled       int      `json:"agent_killed"`
	AgentKillRatio    float64  `json:"agent_kill_ratio"` // -1 when no viable mutants
	ExistingTests     int      `json:"existing_tests"`
	ExistingKilled    int      `json:"existing_killed"`
	ExistingKillRatio float64  `json:"existing_kill_ratio"`
	TestTimeout       string   `json:"test_timeout,omitempty"`
	Mutants           []Mutant `json:"mutants"`
}

// Func is a changed function.
type Func struct {
	Name         string   `json:"name"`
	File         string   `json:"file"`
	Line         int      `json:"line"`
	Kind         string   `json:"kind"`
	ChangedLines []int    `json:"changed_lines"`
	ChangedText  []string `json:"changed_text"`
}

// Change summarises the diff.
type Change struct {
	SourceFiles   []string `json:"source_files"`
	TestFiles     []string `json:"test_files"`
	ChangedFuncs  []Func   `json:"changed_funcs"`
	ExistingTests int      `json:"existing_tests"`
	FixSite       string   `json:"fix_site"`
	Unattributed  []string `json:"unattributed,omitempty"`
}

// JSON writes the report as indented JSON.
func JSON(w io.Writer, r *Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(r)
}

func ratio(k, v int) string {
	if v == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%d/%d (%d%%)", k, v, int(math.Round(100*float64(k)/float64(v))))
}

func smellKinds(ss []smells.Smell) string {
	seen := map[smells.Kind]bool{}
	var out []string
	for _, s := range ss {
		if !seen[s.Kind] {
			seen[s.Kind] = true
			out = append(out, string(s.Kind))
		}
	}
	if len(out) == 0 {
		return "-"
	}
	return strings.Join(out, ", ")
}

// Text writes a terminal-friendly report.
func Text(w io.Writer, r *Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "Hollow audit\n  base:    %s\n  patched: %s\n\n", r.Base, r.Patched)
	fmt.Fprintf(&b, "SUITE: %s\n%s\n\n", r.Suite.Verdict, wrap(r.Suite.Explanation, 88, "  "))
	if len(r.Tests) > 0 {
		b.WriteString("TESTS\n")
		for _, t := range r.Tests {
			fmt.Fprintf(&b, "  %-15s %s  (%s:%d)\n", t.Verdict, t.Name, t.File, t.Line)
			fmt.Fprintf(&b, "    base: %s  patched: %s  smells: %s  kills: %s\n",
				t.Base.Status, t.Patched.Status, smellKinds(t.Smells), killsText(t, r.Mutation))
			b.WriteString(wrap(t.Explanation, 88, "    ") + "\n\n")
		}
	}
	m := r.Mutation
	if m.Enabled {
		fmt.Fprintf(&b, "MUTATION (scope: %s)\n", m.Scope)
		fmt.Fprintf(&b, "  sites %d, generated %d, viable %d, unviable %d\n", m.Sites, m.Generated, m.Viable, m.Unviable)
		fmt.Fprintf(&b, "  agent tests kill     %s\n", ratio(m.AgentKilled, m.Viable))
		fmt.Fprintf(&b, "  existing tests kill  %s  (%d pre-existing tests)\n", ratio(m.ExistingKilled, m.Viable), m.ExistingTests)
		var surv []string
		for _, mu := range m.Mutants {
			if mu.Viable && len(mu.KilledByAgent) == 0 {
				surv = append(surv, fmt.Sprintf("    %s:%d  `%s` → `%s`", mu.File, mu.Line, mu.Original, mu.Replacement))
			}
		}
		if len(surv) > 0 {
			b.WriteString("  survivors (not killed by agent tests):\n" + strings.Join(surv, "\n") + "\n")
		}
		b.WriteString("\n")
	}
	for _, wn := range r.Warnings {
		fmt.Fprintf(&b, "warning: %s\n", wn)
	}
	fmt.Fprintf(&b, "(%.1fs)\n", r.DurationSeconds)
	_, err := io.WriteString(w, b.String())
	return err
}

func killsText(t Test, m Mutation) string {
	if !m.Enabled {
		return "-"
	}
	return ratio(t.MutantsKilled, m.Viable)
}

// Markdown writes the report as a Markdown document.
func Markdown(w io.Writer, r *Report) error {
	var b strings.Builder
	b.WriteString("# Hollow audit\n\n")
	fmt.Fprintf(&b, "- base: `%s`\n- patched: `%s`\n- fix: %s\n\n", r.Base, r.Patched, r.Change.FixSite)
	fmt.Fprintf(&b, "## Suite verdict: **%s**\n\n%s\n\n", r.Suite.Verdict, r.Suite.Explanation)
	if len(r.Tests) > 0 {
		b.WriteString("## Agent-written tests\n\n")
		b.WriteString("| Test | Verdict | Base | Patched | Smells | Mutants killed |\n|---|---|---|---|---|---|\n")
		for _, t := range r.Tests {
			fmt.Fprintf(&b, "| `%s` (%s:%d) | %s | %s | %s | %s | %s |\n", t.Name, t.File, t.Line, t.Verdict, t.Base.Status, t.Patched.Status, smellKinds(t.Smells), killsText(t, r.Mutation))
		}
		b.WriteString("\n")
		for _, t := range r.Tests {
			fmt.Fprintf(&b, "### `%s` — %s\n\n%s\n\n", t.Name, t.Verdict, t.Explanation)
			if len(t.Smells) > 0 {
				for _, s := range t.Smells {
					fmt.Fprintf(&b, "- **%s** (line %d): %s\n", s.Kind, s.Line, s.Detail)
				}
				b.WriteString("\n")
			}
		}
	}
	m := r.Mutation
	if m.Enabled {
		fmt.Fprintf(&b, "## Mutation testing (scope: %s)\n\n", m.Scope)
		fmt.Fprintf(&b, "%d sites, %d mutants generated, %d viable, %d unviable (did not compile).\n\n", m.Sites, m.Generated, m.Viable, m.Unviable)
		fmt.Fprintf(&b, "- agent tests kill **%s**\n- pre-existing tests (%d) kill %s\n\n", ratio(m.AgentKilled, m.Viable), m.ExistingTests, ratio(m.ExistingKilled, m.Viable))
		if len(m.Mutants) > 0 {
			b.WriteString("| # | Location | Operator | Mutation | Agent | Existing |\n|---|---|---|---|---|---|\n")
			ms := append([]Mutant(nil), m.Mutants...)
			sort.SliceStable(ms, func(i, j int) bool { return ms[i].ID < ms[j].ID })
			for _, mu := range ms {
				agent, existing := "survived", "survived"
				if !mu.Viable {
					agent, existing = "unviable", "unviable"
				} else {
					if len(mu.KilledByAgent) > 0 {
						agent = "killed"
					}
					if mu.KilledExisting {
						existing = "killed"
					}
				}
				fmt.Fprintf(&b, "| %d | %s:%d `%s` | %s | `%s` → `%s` | %s | %s |\n", mu.ID, mu.File, mu.Line, mu.Func, mu.Operator,
					strings.ReplaceAll(mu.Original, "|", `\|`), strings.ReplaceAll(mu.Replacement, "|", `\|`), agent, existing)
			}
			b.WriteString("\n")
		}
	}
	if len(r.Warnings) > 0 {
		b.WriteString("## Warnings\n\n")
		for _, wn := range r.Warnings {
			fmt.Fprintf(&b, "- %s\n", wn)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "_Audit took %.1fs. Thresholds: STRONG needs a credible regression test, no broken test and a kill ratio of at least %.0f%%._\n",
		r.DurationSeconds, 100*r.Thresholds.StrongKillRatio)
	_, err := io.WriteString(w, b.String())
	return err
}

// wrap word-wraps s to width with the given indent.
func wrap(s string, width int, indent string) string {
	words := strings.Fields(s)
	var lines []string
	cur := indent
	for _, w := range words {
		if len(cur) > len(indent) && len(cur)+1+len(w) > width {
			lines = append(lines, cur)
			cur = indent
		}
		if len(cur) > len(indent) {
			cur += " "
		}
		cur += w
	}
	if strings.TrimSpace(cur) != "" {
		lines = append(lines, cur)
	}
	return strings.Join(lines, "\n")
}
