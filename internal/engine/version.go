package engine

import (
	"fmt"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
	"github.com/marekbrtkwcz/qakit/internal/version"
)

// compareQakitVersions compares qakit versions via the shared dotted-version
// comparison. Non-numeric versions (e.g. "dev") compare as equal.
func compareQakitVersions(a, b string) int {
	return version.Compare(a, b)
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
