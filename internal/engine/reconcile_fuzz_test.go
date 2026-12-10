package engine

import (
	"path/filepath"
	"strings"
	"testing"
)

// FuzzSafeJoin guards the write/delete path guard: no matter what a tampered
// .qakit.json puts in a file path, a successful join must stay inside the
// target directory, and every absolute or escaping path must be rejected.
func FuzzSafeJoin(f *testing.F) {
	seeds := []string{
		"AGENTS.md",
		"a/b/c.md",
		".",
		"..",
		"../escape.md",
		"a/../../x",
		"/abs/path",
		"C:\\abs\\win",
		"C:/abs/win",
		`\\server\share`,
		`a\b`,
		"..\\win\\escape",
		"a/./b",
		"a//b",
		"~/home",
		"....//x",
		"",
		"a b/c d.md",
		"\x00nul",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, rel string) {
		dir := filepath.Join("base", "repo")
		got, err := safeJoin(dir, rel)

		// Contract: non-local input is always rejected.
		if !filepath.IsLocal(filepath.FromSlash(rel)) && err == nil {
			t.Fatalf("safeJoin(%q) = %q, want rejection of non-local path", rel, got)
		}
		if err != nil {
			return
		}
		// Contract: a successful join never escapes dir.
		relGot, err := filepath.Rel(dir, got)
		if err != nil {
			return // e.g. NUL byte: not a meaningful escape, filesystem rejects it later
		}
		if relGot == ".." || strings.HasPrefix(relGot, ".."+string(filepath.Separator)) {
			t.Fatalf("safeJoin(%q) escaped the target dir: %q", rel, got)
		}
	})
}
