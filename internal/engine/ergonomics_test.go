package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func TestListReturnsPresetsModulesAndAdapters(t *testing.T) {
	res, err := engine.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(res.Presets) < 4 {
		t.Fatalf("expected at least 4 presets, got %+v", res.Presets)
	}
	if len(res.Modules) < 3 {
		t.Fatalf("expected at least 3 modules, got %+v", res.Modules)
	}
	if len(res.Adapters) < 5 {
		t.Fatalf("expected at least 5 adapters, got %+v", res.Adapters)
	}

	foundUX := false
	for _, m := range res.Modules {
		if m.Name == "ux-wcag" {
			foundUX = true
			if len(m.Presets) == 0 || m.Description == "" {
				t.Fatalf("expected ux-wcag to have description and preset list, got %+v", m)
			}
		}
	}
	if !foundUX {
		t.Fatalf("expected ux-wcag in module catalog")
	}
}

func TestRemoveDetachesModuleCleansManagedAndKeepsStarterFiles(t *testing.T) {
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "web-e2e",
		Adapters: []string{"agy", "claude"},
		Modules:  []string{"ux-wcag", "ci-pipeline"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Dry-run remove must not delete anything.
	dryRes, err := engine.Remove(engine.RemoveOptions{
		Dir:     dir,
		Modules: []string{"+ux-wcag"},
		DryRun:  true,
	})
	if err != nil {
		t.Fatalf("Remove dry-run failed: %v", err)
	}
	if strings.Join(dryRes.RemovedModules, ",") != "ux-wcag" {
		t.Fatalf("expected removed [ux-wcag], got %v", dryRes.RemovedModules)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude", "agents", "qa-ux-auditor.md")); err != nil {
		t.Fatalf("dry-run must not delete managed module file: %v", err)
	}

	// Real remove: deletes managed skill/agent, untracks starter test without deleting it.
	res, err := engine.Remove(engine.RemoveOptions{
		Dir:     dir,
		Modules: []string{"ux-wcag"},
	})
	if err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	if strings.Join(res.Modules, ",") != "ci-pipeline" {
		t.Fatalf("expected remaining modules [ci-pipeline], got %v", res.Modules)
	}
	if got := actionFor(t, res.Files, ".claude/agents/qa-ux-auditor.md"); got != engine.ActionRemove {
		t.Fatalf("expected qa-ux-auditor.md removed, got %q", got)
	}
	if got := actionFor(t, res.Files, "tests/a11y.spec.ts"); got != engine.ActionUntrack {
		t.Fatalf("expected starter test untracked, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude", "agents", "qa-ux-auditor.md")); !os.IsNotExist(err) {
		t.Fatalf("expected qa-ux-auditor.md deleted from disk")
	}
	if _, err := os.Stat(filepath.Join(dir, "tests", "a11y.spec.ts")); err != nil {
		t.Fatalf("starter test must never be deleted: %v", err)
	}

	// Removing an unattached module returns an error.
	if _, err := engine.Remove(engine.RemoveOptions{Dir: dir, Modules: []string{"ux-wcag"}}); err == nil {
		t.Fatalf("expected error removing unattached module")
	}
}

func TestDiffReportsUnifiedDiffsForDriftedFiles(t *testing.T) {
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Clean repo -> empty diff.
	clean, err := engine.Diff(engine.DiffOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Diff clean failed: %v", err)
	}
	if len(clean.Entries) != 0 {
		t.Fatalf("expected 0 diff entries on clean repo, got %d", len(clean.Entries))
	}

	// Modify managed CLAUDE.md and edit unmanaged AGENTS.md (unmanaged must be ignored by diff).
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("@AGENTS.md\n# extra line\n"), 0o644); err != nil {
		t.Fatalf("edit CLAUDE.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# Local project overlay\n"), 0o644); err != nil {
		t.Fatalf("edit AGENTS.md: %v", err)
	}

	res, err := engine.Diff(engine.DiffOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Diff failed: %v", err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("expected 1 diff entry (CLAUDE.md), got %+v", res.Entries)
	}
	entry := res.Entries[0]
	if entry.Path != "CLAUDE.md" || entry.State != engine.StatusModified {
		t.Fatalf("unexpected diff entry: %+v", entry)
	}
	if !strings.Contains(entry.Diff, "--- a/CLAUDE.md") || !strings.Contains(entry.Diff, "-# extra line") {
		t.Fatalf("expected unified diff content, got:\n%s", entry.Diff)
	}
}
