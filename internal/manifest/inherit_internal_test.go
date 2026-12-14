package manifest

import (
	"os"
	"path/filepath"
	"testing"
)

// TestIsStrictAncestorFilesystemRoot pins the root-of-volume case: a
// filesystem root already ends with a separator ("/" or `C:\`), so appending
// another one made every child look unrelated and a manifest at the root
// could never be extended.
func TestIsStrictAncestorFilesystemRoot(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.VolumeName(wd) + string(filepath.Separator)
	child := filepath.Join(root, "repo")
	grandchild := filepath.Join(child, "api")

	cases := []struct {
		parent, child string
		want          bool
	}{
		{root, child, true},
		{root, grandchild, true},
		{child, grandchild, true},
		{root, root, false},
		{child, child, false},
		{grandchild, child, false},
		{filepath.Join(root, "re"), child, false}, // name prefix is not an ancestor
	}
	for _, c := range cases {
		if got := isStrictAncestor(c.parent, c.child); got != c.want {
			t.Errorf("isStrictAncestor(%q, %q) = %v, want %v", c.parent, c.child, got, c.want)
		}
	}
}

func TestRebaseExclude(t *testing.T) {
	cases := []struct {
		entry, wsRel string
		want         string
		keep         bool
	}{
		{"node_modules", "api", "node_modules", true},  // bare name: matches names anywhere
		{"*.gen.go", "api", "*.gen.go", true},          // bare glob: matches names anywhere
		{"api/gen", "api", "gen", true},                // inside the workspace: rebased
		{"api/gen/*.go", "api", "gen/*.go", true},      // glob under the workspace: rebased
		{"*/tmp", "api", "tmp", true},                  // wildcard segment matching the workspace
		{"web/dist", "api", "", false},                 // a sibling's path never reaches the workspace
		{"docs/legacy", "api", "", false},              // root-level path outside the workspace
		{"packages/*", "packages/api", "*", true},      // the workspace itself is excluded
		{"packages", "packages/api", "packages", true}, // bare name keeps name semantics
		{"packages/api", "packages/api", "*", true},    // exact workspace path
		{"packages/api/x", "packages/api", "x", true},  // nested workspace
		{"packages/web/x", "packages/api", "", false},  // diverges on a later segment
		{"[", "api", "[", true},                        // malformed glob stays a literal name
		{"api/[/x", "api", "[/x", true},                // malformed pattern beyond the workspace
	}
	for _, c := range cases {
		got, keep := rebaseExclude(c.entry, c.wsRel)
		if got != c.want || keep != c.keep {
			t.Errorf("rebaseExclude(%q, %q) = (%q, %v), want (%q, %v)", c.entry, c.wsRel, got, keep, c.want, c.keep)
		}
	}
}
