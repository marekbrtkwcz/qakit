package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func driftFile(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, ".claude", "agents", "qa-planner.md")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	if _, werr := f.WriteString("\nlocal edit\n"); werr != nil {
		t.Fatalf("edit %s: %v", path, werr)
	}
	if cerr := f.Close(); cerr != nil {
		t.Fatalf("close %s: %v", path, cerr)
	}
}

func TestDiffRecursiveReportsOnlyTheDriftedWorkspace(t *testing.T) {
	root := mustAbs(t, t.TempDir()) // canonical: the engine reports EvalSymlinks paths (Windows 8.3, macOS /private/var)
	initRepo(t, root)
	ws := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)
	setWorkspaces(t, root, []string{"services/*"})

	res, err := engine.DiffRecursive(engine.DiffOptions{Dir: root})
	if err != nil {
		t.Fatalf("DiffRecursive: %v", err)
	}
	if res.Root != root || len(res.Workspaces) != 2 {
		t.Fatalf("expected root plus one workspace, got %+v", res)
	}
	if res.HasDrift() {
		t.Fatalf("a clean monorepo must report no drift: %+v", res)
	}

	driftFile(t, ws)
	res, err = engine.DiffRecursive(engine.DiffOptions{Dir: root})
	if err != nil {
		t.Fatalf("DiffRecursive after drift: %v", err)
	}
	if !res.HasDrift() {
		t.Fatalf("the drifted workspace must be reported: %+v", res)
	}
	drifted := false
	for _, w := range res.Workspaces {
		if w.Dir == ws {
			drifted = true
			if w.Err != "" || len(w.Diff.Entries) == 0 {
				t.Fatalf("expected drift entries for %s, got %+v", ws, w)
			}
			// Side "a" is the drifted disk file, side "b" the planned asset.
			if entry := w.Diff.Entries[0]; !strings.Contains(entry.Diff, "-local edit") {
				t.Fatalf("the unified diff must show the local edit:\n%s", entry.Diff)
			}
		}
	}
	if !drifted {
		t.Fatalf("workspace %s missing from the result: %+v", ws, res)
	}

	// A workspace that cannot be loaded reports an error instead of vanishing.
	if werr := os.WriteFile(filepath.Join(ws, manifest.FileName), []byte("{not json"), 0o644); werr != nil {
		t.Fatalf("break workspace manifest: %v", werr)
	}
	res, err = engine.DiffRecursive(engine.DiffOptions{Dir: root})
	if err != nil {
		t.Fatalf("DiffRecursive with a broken workspace: %v", err)
	}
	if !res.HasDrift() {
		t.Fatalf("a broken workspace must count as drift: %+v", res)
	}
	for _, w := range res.Workspaces {
		if w.Dir == ws && w.Err == "" {
			t.Fatalf("expected the workspace error to surface, got %+v", w)
		}
	}
}

func TestReportRecursiveAggregatesPerWorkspaceHistory(t *testing.T) {
	root := mustAbs(t, t.TempDir()) // canonical: the engine reports EvalSymlinks paths (Windows 8.3, macOS /private/var)
	initRepo(t, root)
	ws := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)
	setWorkspaces(t, root, []string{"services/*"})

	if err := engine.AppendHistory(ws, engine.HistoryEntry{
		Timestamp:  "2026-12-14T12:00:00Z",
		Command:    "verify",
		Passed:     true,
		Preset:     "ai-overlay",
		FlakyGates: []string{"tests"},
	}); err != nil {
		t.Fatalf("seed workspace history: %v", err)
	}

	res, err := engine.ReportRecursive(engine.ReportOptions{Dir: root})
	if err != nil {
		t.Fatalf("ReportRecursive: %v", err)
	}
	if res.Root != root || len(res.Workspaces) != 2 {
		t.Fatalf("expected root plus one workspace, got %+v", res)
	}
	for _, w := range res.Workspaces {
		if w.Err != "" {
			t.Fatalf("unexpected workspace error: %+v", w)
		}
		if w.Dir == ws {
			if !w.Report.Exists || w.Report.TotalRuns != 1 || w.Report.PassedRuns != 1 {
				t.Fatalf("expected the seeded run in the workspace, got %+v", w.Report)
			}
			if len(w.Report.TopFlakyGates) != 1 || w.Report.TopFlakyGates[0].Gate != "tests" {
				t.Fatalf("expected the flaky gate in the trend, got %+v", w.Report.TopFlakyGates)
			}
			continue
		}
		// The root never opted into recording: that is an empty report, not an error.
		if w.Report.Exists || w.Report.TotalRuns != 0 {
			t.Fatalf("the root must report exists=false, got %+v", w.Report)
		}
	}
}
