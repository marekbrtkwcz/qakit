package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestDiffRequiresManifest(t *testing.T) {
	_, err := Diff(DiffOptions{Dir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "run 'qakit init' first") {
		t.Fatalf("expected missing-manifest error, got %v", err)
	}
}

func TestDiffCleanRepoHasNoEntries(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}, QakitVersion: "0.5.0"}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	res, err := Diff(DiffOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Diff failed: %v", err)
	}
	if len(res.Entries) != 0 {
		t.Fatalf("expected no diff entries on a clean repo, got %+v", res.Entries)
	}
	if res.Preset != "ai-overlay" || len(res.Adapters) != 1 || res.Adapters[0] != "agy" {
		t.Fatalf("unexpected diff result header: %+v", res)
	}
}

// Diff must classify every drift state: modified, missing, outdated, orphaned.
func TestDiffReportsAllDriftStates(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}, QakitVersion: "0.5.0"}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	managed := ".agents/skills/qa-quality-gates/SKILL.md"
	missing := ".agents/skills/qa-workflow-routing/SKILL.md"
	outdatedRel := ".agents/skills/qa-planner/SKILL.md"

	// modified: disk content differs from both planned and recorded SHA.
	modPath := filepath.Join(dir, filepath.FromSlash(managed))
	if err := os.WriteFile(modPath, []byte("# modified by hand\n"), 0o644); err != nil {
		t.Fatalf("seed modified: %v", err)
	}

	// missing: planned managed file deleted from disk.
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(missing))); err != nil {
		t.Fatalf("remove planned file: %v", err)
	}

	// outdated: disk matches the recorded SHA but the embedded asset moved on.
	outPath := filepath.Join(dir, filepath.FromSlash(outdatedRel))
	if err := os.WriteFile(outPath, []byte("# stale but tracked\n"), 0o644); err != nil {
		t.Fatalf("seed outdated: %v", err)
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	m.Files[outdatedRel] = manifest.FileEntry{
		SHA256:  manifest.SHA256Hex([]byte("# stale but tracked\n")),
		Managed: true,
	}
	// orphan: tracked in the manifest but no longer planned, still on disk.
	m.Files["legacy/old-rule.md"] = manifest.FileEntry{SHA256: manifest.SHA256Hex([]byte("# legacy\n")), Managed: true}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	legacyPath := filepath.Join(dir, "legacy", "old-rule.md")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir legacy: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte("# legacy\n"), 0o644); err != nil {
		t.Fatalf("seed orphan: %v", err)
	}

	res, err := Diff(DiffOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Diff failed: %v", err)
	}
	byPath := map[string]DiffEntry{}
	for _, e := range res.Entries {
		byPath[e.Path] = e
	}

	mod, ok := byPath[managed]
	if !ok || mod.State != StatusModified || !mod.Managed {
		t.Fatalf("expected modified entry for %s, got %+v (exists=%v)", managed, mod, ok)
	}
	if !strings.Contains(mod.Diff, "--- a/"+managed) || !strings.Contains(mod.Diff, "+++ b/"+managed) ||
		!strings.Contains(mod.Diff, "-# modified by hand") || !strings.Contains(mod.Diff, "@@ ") {
		t.Fatalf("modified diff missing expected hunks:\n%s", mod.Diff)
	}

	mis, ok := byPath[missing]
	if !ok || mis.State != StatusMissing {
		t.Fatalf("expected missing entry for %s, got %+v (exists=%v)", missing, mis, ok)
	}
	if !strings.Contains(mis.Diff, "+++ b/"+missing) || strings.Contains(mis.Diff, "-") && !strings.Contains(mis.Diff, "+") {
		t.Fatalf("missing diff should be pure addition:\n%s", mis.Diff)
	}

	out, ok := byPath[outdatedRel]
	if !ok || out.State != StatusOutdated {
		t.Fatalf("expected outdated entry for %s, got %+v (exists=%v)", outdatedRel, out, ok)
	}
	if !strings.Contains(out.Diff, "-# stale but tracked") {
		t.Fatalf("outdated diff should show disk content removed:\n%s", out.Diff)
	}

	orphan, ok := byPath["legacy/old-rule.md"]
	if !ok || orphan.State != StatusOrphaned || !orphan.Managed {
		t.Fatalf("expected orphaned entry for legacy/old-rule.md, got %+v (exists=%v)", orphan, ok)
	}
	if !strings.Contains(orphan.Diff, "-# legacy") || !strings.Contains(orphan.Diff, "+++ b/legacy/old-rule.md") {
		t.Fatalf("orphan diff should be pure deletion:\n%s", orphan.Diff)
	}
}

func TestUnifiedDiff(t *testing.T) {
	if got := unifiedDiff("f.txt", "same\n", "same\n"); got != "" {
		t.Fatalf("expected empty diff for identical inputs, got %q", got)
	}

	got := unifiedDiff("f.txt", "line1\nold\nline3\n", "line1\nnew\nline3\n")
	for _, want := range []string{"--- a/f.txt\n", "+++ b/f.txt\n", "@@ -1,3 +1,3 @@\n", " line1", "-old", "+new"} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in unified diff:\n%s", want, got)
		}
	}

	// Pure addition: oldStart/newStart adjust for the empty side.
	added := unifiedDiff("f.txt", "", "a\nb\n")
	if !strings.Contains(added, "@@ -0,0 +1,2 @@") || !strings.Contains(added, "+a") {
		t.Fatalf("unexpected addition diff:\n%s", added)
	}
}

func TestDiffLinesFallbackForHugeInputs(t *testing.T) {
	orig := maxLCSCells
	t.Cleanup(func() { maxLCSCells = orig })
	maxLCSCells = 4

	a := []string{"a1", "a2", "a3", "a4", "a5"}
	b := []string{"b1"}
	ops := diffLines(a, b)
	if len(ops) != len(a)+len(b) {
		t.Fatalf("fallback should emit all deletions then all additions, got %d ops", len(ops))
	}
	for i, op := range ops[:len(a)] {
		if op.kind != '-' || op.line != a[i] {
			t.Fatalf("op %d = %+v, want deletion of %q", i, op, a[i])
		}
	}
	for i, op := range ops[len(a):] {
		if op.kind != '+' || op.line != b[i] {
			t.Fatalf("op %d = %+v, want addition of %q", len(a)+i, op, b[i])
		}
	}
}

func TestDiffLinesLCS(t *testing.T) {
	ops := diffLines([]string{"a", "b", "c"}, []string{"a", "x", "c"})
	kinds := ""
	for _, op := range ops {
		kinds += string(op.kind)
	}
	if kinds != " -+ " {
		t.Fatalf("expected ' -+ ' op sequence, got %q (%+v)", kinds, ops)
	}
}

func TestSplitLines(t *testing.T) {
	if got := splitLines(""); got != nil {
		t.Fatalf("splitLines(\"\") = %v, want nil", got)
	}
	if got := splitLines("a\nb\n"); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("splitLines trailing newline = %v", got)
	}
	if got := splitLines("a\nb"); len(got) != 2 || got[1] != "b" {
		t.Fatalf("splitLines without trailing newline = %v", got)
	}
}
