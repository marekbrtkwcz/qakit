package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestSyncUpdatesUnmodifiedManagedFileCleanly(t *testing.T) {
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Simulate an older managed .claude/agents/qa-planner.md whose hash matches the manifest.
	managedRel := ".claude/agents/qa-planner.md"
	managedPath := filepath.Join(dir, filepath.FromSlash(managedRel))
	origContent, err := os.ReadFile(managedPath)
	if err != nil {
		t.Fatalf("read original %s: %v", managedRel, err)
	}
	oldContent := []byte("# old generated planner\n")
	if err := os.WriteFile(managedPath, oldContent, 0o644); err != nil {
		t.Fatalf("write old %s: %v", managedRel, err)
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	m.Files[managedRel] = manifest.FileEntry{
		SHA256:  manifest.SHA256Hex(oldContent),
		Managed: true,
	}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	res, err := engine.Sync(engine.SyncOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if res.Conflicts != 0 {
		t.Fatalf("expected 0 conflicts, got %d", res.Conflicts)
	}

	updated, err := os.ReadFile(managedPath)
	if err != nil {
		t.Fatalf("read %s: %v", managedRel, err)
	}
	if string(updated) != string(origContent) {
		t.Fatalf("expected %s to be updated cleanly, got %q", managedRel, string(updated))
	}

	foundUpdate := false
	for _, f := range res.Files {
		if f.Path == managedRel && f.Action == engine.ActionUpdate {
			foundUpdate = true
		}
	}
	if !foundUpdate {
		t.Fatalf("expected ActionUpdate for %s, got %+v", managedRel, res.Files)
	}
}

func TestSyncProtectsLocallyEditedManagedFileAndRespectsForce(t *testing.T) {
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// User manually edits both managed .claude/agents/qa-planner.md and unmanaged AGENTS.md.
	managedRel := ".claude/agents/qa-planner.md"
	managedPath := filepath.Join(dir, filepath.FromSlash(managedRel))
	origManaged, err := os.ReadFile(managedPath)
	if err != nil {
		t.Fatalf("read %s: %v", managedRel, err)
	}
	customManaged := []byte("# local note\n")
	customAgents := []byte("# Local Domain Rules\n")
	if err := os.WriteFile(managedPath, customManaged, 0o644); err != nil {
		t.Fatalf("edit %s: %v", managedRel, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), customAgents, 0o644); err != nil {
		t.Fatalf("edit AGENTS.md: %v", err)
	}

	// Default sync must skip the locally modified managed file.
	res, err := engine.Sync(engine.SyncOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if res.Conflicts != 1 {
		t.Fatalf("expected 1 conflict, got %d", res.Conflicts)
	}
	gotManaged, _ := os.ReadFile(managedPath)
	if string(gotManaged) != string(customManaged) {
		t.Fatalf("%s was overwritten without --force", managedRel)
	}

	// Dry-run with --force must not write anything.
	dryRes, err := engine.Sync(engine.SyncOptions{Dir: dir, DryRun: true, Force: true})
	if err != nil {
		t.Fatalf("Sync dry-run failed: %v", err)
	}
	if dryRes.Conflicts != 0 {
		t.Fatalf("expected 0 conflicts with --force dry-run, got %d", dryRes.Conflicts)
	}
	gotManaged, _ = os.ReadFile(managedPath)
	if string(gotManaged) != string(customManaged) {
		t.Fatalf("%s was modified during --dry-run", managedRel)
	}

	// Applying with --force overwrites managed file but NEVER overwrites AGENTS.md.
	forceRes, err := engine.Sync(engine.SyncOptions{Dir: dir, Force: true})
	if err != nil {
		t.Fatalf("Sync --force failed: %v", err)
	}
	if forceRes.Conflicts != 0 {
		t.Fatalf("expected 0 conflicts with --force, got %d", forceRes.Conflicts)
	}
	gotManaged, _ = os.ReadFile(managedPath)
	if string(gotManaged) != string(origManaged) {
		t.Fatalf("expected %s to be overwritten with --force", managedRel)
	}
	gotAgents, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if string(gotAgents) != string(customAgents) {
		t.Fatalf("AGENTS.md must never be overwritten even with --force")
	}
}
