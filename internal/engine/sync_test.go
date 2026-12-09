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

	// Simulate an older managed CLAUDE.md whose hash matches the manifest.
	oldContent := []byte("# old generated CLAUDE.md\n")
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), oldContent, 0o644); err != nil {
		t.Fatalf("write old CLAUDE.md: %v", err)
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	m.Files["CLAUDE.md"] = manifest.FileEntry{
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

	updated, err := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if err != nil {
		t.Fatalf("read CLAUDE.md: %v", err)
	}
	if string(updated) != "@AGENTS.md\n" {
		t.Fatalf("expected CLAUDE.md to be updated to @AGENTS.md, got %q", string(updated))
	}

	foundUpdate := false
	for _, f := range res.Files {
		if f.Path == "CLAUDE.md" && f.Action == engine.ActionUpdate {
			foundUpdate = true
		}
	}
	if !foundUpdate {
		t.Fatalf("expected ActionUpdate for CLAUDE.md, got %+v", res.Files)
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

	// User manually edits both managed CLAUDE.md and unmanaged AGENTS.md.
	customClaude := []byte("@AGENTS.md\n# local note\n")
	customAgents := []byte("# Local Domain Rules\n")
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), customClaude, 0o644); err != nil {
		t.Fatalf("edit CLAUDE.md: %v", err)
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
	gotClaude, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if string(gotClaude) != string(customClaude) {
		t.Fatalf("CLAUDE.md was overwritten without --force")
	}

	// Dry-run with --force must not write anything.
	dryRes, err := engine.Sync(engine.SyncOptions{Dir: dir, DryRun: true, Force: true})
	if err != nil {
		t.Fatalf("Sync dry-run failed: %v", err)
	}
	if dryRes.Conflicts != 0 {
		t.Fatalf("expected 0 conflicts with --force dry-run, got %d", dryRes.Conflicts)
	}
	gotClaude, _ = os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if string(gotClaude) != string(customClaude) {
		t.Fatalf("CLAUDE.md was modified during --dry-run")
	}

	// Applying with --force overwrites managed CLAUDE.md but NEVER overwrites AGENTS.md.
	forceRes, err := engine.Sync(engine.SyncOptions{Dir: dir, Force: true})
	if err != nil {
		t.Fatalf("Sync --force failed: %v", err)
	}
	if forceRes.Conflicts != 0 {
		t.Fatalf("expected 0 conflicts with --force, got %d", forceRes.Conflicts)
	}
	gotClaude, _ = os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if string(gotClaude) != "@AGENTS.md\n" {
		t.Fatalf("expected CLAUDE.md to be overwritten with --force, got %q", string(gotClaude))
	}
	gotAgents, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if string(gotAgents) != string(customAgents) {
		t.Fatalf("AGENTS.md must never be overwritten even with --force")
	}
}
