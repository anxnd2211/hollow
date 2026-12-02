// Package tags normalises user-supplied tag lists.
package tags

import (
	"sort"
	"strings"
)

// Normalize trims spaces and a leading '#', lower-cases, drops empty and
// duplicate tags, sorts, and keeps at most max tags (max <= 0 means no
// limit). It must not modify the caller's slice.
func Normalize(tags []string, max int) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, t := range tags {
		t = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(t), "#"))
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	sort.Strings(out)
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out
}
