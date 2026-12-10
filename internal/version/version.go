// Package version provides dotted numeric version comparison shared by the
// engine (downgrade guard) and doctor (runtime version checks).
package version

import (
	"strconv"
	"strings"
)

// Compare compares two dotted version strings (e.g. "0.4.2" vs "0.10.0"),
// ignoring an optional "v" prefix. It returns -1, 0, or 1. Versions that are
// not plain dotted numbers (e.g. "dev", "23.6.0-nightly") compare as equal
// (0), so unknown formats never fail a check.
func Compare(a, b string) int {
	parse := func(v string) []int {
		parts := strings.Split(strings.TrimSpace(strings.TrimPrefix(v, "v")), ".")
		nums := make([]int, 0, len(parts))
		for _, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil {
				return nil
			}
			nums = append(nums, n)
		}
		return nums
	}
	an, bn := parse(a), parse(b)
	if an == nil || bn == nil {
		return 0
	}
	n := len(an)
	if len(bn) > n {
		n = len(bn)
	}
	for i := 0; i < n; i++ {
		av, bv := 0, 0
		if i < len(an) {
			av = an[i]
		}
		if i < len(bn) {
			bv = bn[i]
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	return 0
}

// AtLeast reports whether a >= b. An unparseable a (e.g. a non-numeric build
// channel) passes, so version checks stay informational rather than blocking.
func AtLeast(a, b string) bool {
	return Compare(a, b) >= 0
}
