package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// compareQakitVersions compares two dotted version strings (e.g. "0.4.2" vs "0.10.0").
// It returns -1, 0, or 1. Versions that are not plain dotted numbers (e.g. "dev",
// "0.4.2-beta") compare as equal (0), so unknown formats never trigger the
// downgrade guard.
func compareQakitVersions(a, b string) int {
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

// assertNotDowngrade refuses to reconcile a repository whose .qakit.json was
// written by a newer qakit binary, so an older binary never overwrites newer
// managed content. Developer builds ("dev") and --force bypass the guard.
func assertNotDowngrade(prev *manifest.Manifest, currentVersion string, force bool) error {
	if prev == nil || prev.QakitVersion == "" {
		return nil
	}
	if currentVersion == "" || currentVersion == DefaultQakitVersion || force {
		return nil
	}
	if compareQakitVersions(prev.QakitVersion, currentVersion) > 0 {
		return fmt.Errorf(
			"refusing to downgrade: %s was written by qakit %s, newer than this binary (%s); upgrade qakit first or pass --force to override",
			manifest.FileName, prev.QakitVersion, currentVersion,
		)
	}
	return nil
}

// newerManifestWarning returns a status warning when the manifest was written
// by a newer qakit binary (read-only hint, never an error).
func newerManifestWarning(prev *manifest.Manifest, currentVersion string) string {
	if prev == nil || prev.QakitVersion == "" {
		return ""
	}
	if currentVersion == "" || currentVersion == DefaultQakitVersion {
		return ""
	}
	if compareQakitVersions(prev.QakitVersion, currentVersion) > 0 {
		return fmt.Sprintf(
			"%s was written by qakit %s, newer than this binary (%s); upgrade qakit before running sync to avoid downgrading managed files",
			manifest.FileName, prev.QakitVersion, currentVersion,
		)
	}
	return ""
}
