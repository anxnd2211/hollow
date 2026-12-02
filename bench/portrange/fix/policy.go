// Package netpolicy decides which TCP ports a service may listen on.
package netpolicy

import (
	"fmt"
	"strconv"
	"strings"
)

// Range is an inclusive range of ports: both Lo and Hi are allowed.
type Range struct{ Lo, Hi int }

// ParseRange parses "8000-8080" or a single port such as "443".
func ParseRange(s string) (Range, error) {
	lo, hi, found := strings.Cut(strings.TrimSpace(s), "-")
	a, err := strconv.Atoi(lo)
	if err != nil {
		return Range{}, fmt.Errorf("netpolicy: bad port range %q", s)
	}
	b := a
	if found {
		if b, err = strconv.Atoi(hi); err != nil {
			return Range{}, fmt.Errorf("netpolicy: bad port range %q", s)
		}
	}
	if a > b {
		return Range{}, fmt.Errorf("netpolicy: port range %q is reversed", s)
	}
	return Range{Lo: a, Hi: b}, nil
}

// Policy allows ports in any Allow range unless the port is listed in Deny.
type Policy struct {
	Allow []Range
	Deny  []int
}

// Allows reports whether the policy permits port p. Ports outside 1-65535
// are never allowed.
func (pol Policy) Allows(p int) bool {
	if p <= 0 || p > 65535 {
		return false
	}
	for _, d := range pol.Deny {
		if d == p {
			return false
		}
	}
	for _, r := range pol.Allow {
		if p >= r.Lo && p <= r.Hi {
			return true
		}
	}
	return false
}
