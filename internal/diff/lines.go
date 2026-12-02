package diff

import "strings"

// maxLCSCells bounds the dynamic-programming table; beyond it every line in
// the differing middle section is reported as changed.
const maxLCSCells = 4_000_000

// ChangedLines returns the 0-based indexes of lines in b that are not part
// of a longest common subsequence with a. Lines are compared with leading
// and trailing whitespace removed, so re-indentation is not a change.
func ChangedLines(a, b []string) []int {
	ta := trimAll(a)
	tb := trimAll(b)
	// Strip the common prefix and suffix first: fixes are usually small.
	pre := 0
	for pre < len(ta) && pre < len(tb) && ta[pre] == tb[pre] {
		pre++
	}
	suf := 0
	for suf < len(ta)-pre && suf < len(tb)-pre && ta[len(ta)-1-suf] == tb[len(tb)-1-suf] {
		suf++
	}
	ma := ta[pre : len(ta)-suf]
	mb := tb[pre : len(tb)-suf]
	var out []int
	if len(mb) == 0 {
		return nil
	}
	if len(ma) == 0 || len(ma)*len(mb) > maxLCSCells {
		for i := range mb {
			if mb[i] != "" {
				out = append(out, pre+i)
			}
		}
		return out
	}
	n, m := len(ma), len(mb)
	// dp[i][j] = LCS length of ma[i:], mb[j:]
	dp := make([][]int32, n+1)
	for i := range dp {
		dp[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if ma[i] == mb[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case ma[i] == mb[j]:
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			out = append(out, pre+j)
			j++
		}
	}
	for ; j < m; j++ {
		out = append(out, pre+j)
	}
	// Blank lines are never interesting as "the changed line".
	kept := out[:0]
	for _, k := range out {
		if tb[k] != "" {
			kept = append(kept, k)
		}
	}
	return kept
}

func trimAll(ls []string) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = strings.TrimSpace(l)
	}
	return out
}
