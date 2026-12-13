package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestUninstallPreservesUnmanagedAndHandlesConflicts(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy", "claude"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	// Dry-run must not remove anything.
	dryRes, err := Uninstall(UninstallOptions{Dir: dir, DryRun: true})
	if err != nil {
		t.Fatalf("Uninstall dry-run: %v", err)
	}
	if dryRes.ManifestRemoved || dryRes.Conflicts != 0 {
		t.Fatalf("unexpected dry-run result: %+v", dryRes)
	}
	if _, err := os.Stat(filepath.Join(dir, manifest.FileName)); err != nil {
		t.Fatalf("dry-run removed manifest: %v", err)
	}

	// Edit a managed file locally: uninstall without --force must preserve it and report a conflict.
	managedFile := filepath.Join(dir, ".claude", "agents", "qa-planner.md")
	if err := os.WriteFile(managedFile, []byte("local edit\n"), 0o644); err != nil {
		t.Fatalf("edit managed file: %v", err)
	}
	res, err := Uninstall(UninstallOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Uninstall with conflict: %v", err)
	}
	if res.Conflicts != 1 || res.ManifestRemoved {
		t.Fatalf("expected 1 conflict and manifest retained, got %+v", res)
	}
	if _, err := os.Stat(managedFile); err != nil {
		t.Fatalf("locally edited managed file was deleted without --force: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatalf("AGENTS.md (unmanaged) was deleted: %v", err)
	}

	// Re-run with --force: removes the remaining managed file and .qakit.json, still keeps AGENTS.md.
	forceRes, err := Uninstall(UninstallOptions{Dir: dir, Force: true})
	if err != nil {
		t.Fatalf("Uninstall --force: %v", err)
	}
	if forceRes.Conflicts != 0 || !forceRes.ManifestRemoved {
		t.Fatalf("expected clean force uninstall, got %+v", forceRes)
	}
	if _, err := os.Stat(managedFile); !os.IsNotExist(err) {
		t.Fatalf("expected managed file removed with --force, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, manifest.FileName)); !os.IsNotExist(err) {
		t.Fatalf("expected .qakit.json removed, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatalf("AGENTS.md must never be removed even with --force: %v", err)
	}
}
