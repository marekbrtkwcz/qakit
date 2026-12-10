package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestStatusCleanAndLocalOverlayEditsRemainOK(t *testing.T) {
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Editing unmanaged AGENTS.md is expected and must not report drift.
	customAgents := []byte("# Project-specific QA overlay\n")
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), customAgents, 0o644); err != nil {
		t.Fatalf("edit AGENTS.md: %v", err)
	}

	res, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if res.HasDrift() {
		t.Fatalf("expected no drift, got modified=%d outdated=%d missing=%d", res.Modified, res.Outdated, res.Missing)
	}
	if res.OK != len(res.Files) || res.OK == 0 {
		t.Fatalf("expected all %d files OK, got ok=%d", len(res.Files), res.OK)
	}
}

func TestStatusDetectsModifiedOutdatedMissingWithoutWriting(t *testing.T) {
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// 1. Locally modify managed .claude/agents/qa-refactor.md -> modified.
	refactorRel := ".claude/agents/qa-refactor.md"
	refactorPath := filepath.Join(dir, filepath.FromSlash(refactorRel))
	if err := os.WriteFile(refactorPath, []byte("# local edit\n"), 0o644); err != nil {
		t.Fatalf("edit %s: %v", refactorRel, err)
	}

	// 2. Simulate an older generated .claude/agents/qa-planner.md matching manifest -> outdated.
	plannerRel := ".claude/agents/qa-planner.md"
	oldPlanner := []byte("# old planner\n")
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(plannerRel)), oldPlanner, 0o644); err != nil {
		t.Fatalf("write old planner: %v", err)
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	m.Files[plannerRel] = manifest.FileEntry{
		SHA256:  manifest.SHA256Hex(oldPlanner),
		Managed: true,
	}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	// 3. Delete .claude/agents/qa-writer.md -> missing.
	writerRel := ".claude/agents/qa-writer.md"
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(writerRel))); err != nil {
		t.Fatalf("remove writer: %v", err)
	}

	manifestBefore, err := os.ReadFile(filepath.Join(dir, manifest.FileName))
	if err != nil {
		t.Fatalf("read manifest before status: %v", err)
	}

	res, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if !res.HasDrift() {
		t.Fatalf("expected drift to be detected")
	}
	if res.Modified != 1 || res.Outdated != 1 || res.Missing != 1 {
		t.Fatalf("expected 1 modified, 1 outdated, 1 missing; got modified=%d outdated=%d missing=%d",
			res.Modified, res.Outdated, res.Missing)
	}

	states := map[string]engine.FileState{}
	for _, f := range res.Files {
		states[f.Path] = f.State
	}
	if states[refactorRel] != engine.StatusModified {
		t.Fatalf("expected %s modified, got %q", refactorRel, states[refactorRel])
	}
	if states[plannerRel] != engine.StatusOutdated {
		t.Fatalf("expected %s outdated, got %q", plannerRel, states[plannerRel])
	}
	if states[writerRel] != engine.StatusMissing {
		t.Fatalf("expected %s missing, got %q", writerRel, states[writerRel])
	}
	if states["AGENTS.md"] != engine.StatusOK {
		t.Fatalf("expected AGENTS.md ok, got %q", states["AGENTS.md"])
	}

	// Verify Status did not touch disk or .qakit.json.
	manifestAfter, err := os.ReadFile(filepath.Join(dir, manifest.FileName))
	if err != nil {
		t.Fatalf("read manifest after status: %v", err)
	}
	if string(manifestBefore) != string(manifestAfter) {
		t.Fatalf("Status must not modify %s", manifest.FileName)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(writerRel))); !os.IsNotExist(err) {
		t.Fatalf("Status must not recreate missing files")
	}
}

func TestStatusIgnoresIntentionallyDeletedUnmanagedOverlay(t *testing.T) {
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"agy"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	if err := os.Remove(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatalf("remove AGENTS.md: %v", err)
	}

	res, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if res.HasDrift() || res.Missing != 0 {
		t.Fatalf("expected 0 missing/drift for intentionally deleted unmanaged overlay, got missing=%d", res.Missing)
	}
}

func TestStatusErrorsWithoutManifest(t *testing.T) {
	dir := t.TempDir()

	if _, err := engine.Status(engine.StatusOptions{Dir: dir}); err == nil {
		t.Fatalf("expected error when .qakit.json is missing")
	}
}

func TestWarningsForCustomClaudeAndGeminiWithoutAgentsRef(t *testing.T) {
	dir := t.TempDir()

	customClaude := []byte("# Custom Claude instructions\n")
	customGemini := []byte("# Custom Gemini instructions\n")
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), customClaude, 0o644); err != nil {
		t.Fatalf("seed CLAUDE.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "GEMINI.md"), customGemini, 0o644); err != nil {
		t.Fatalf("seed GEMINI.md: %v", err)
	}

	initRes, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude", "gemini"},
	})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if len(initRes.Warnings) != 2 {
		t.Fatalf("expected 2 warnings from Init, got %v", initRes.Warnings)
	}
	if !strings.Contains(initRes.Warnings[0], "CLAUDE.md") || !strings.Contains(initRes.Warnings[1], "GEMINI.md") {
		t.Fatalf("unexpected Init warnings: %v", initRes.Warnings)
	}

	// Custom files must never be overwritten.
	gotClaude, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if string(gotClaude) != string(customClaude) {
		t.Fatalf("CLAUDE.md was overwritten: %q", string(gotClaude))
	}

	// Status must report warnings without false drift.
	statusRes, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if statusRes.HasDrift() {
		t.Fatalf("expected no drift for custom CLAUDE.md/GEMINI.md, got modified=%d outdated=%d missing=%d",
			statusRes.Modified, statusRes.Outdated, statusRes.Missing)
	}
	if len(statusRes.Warnings) != 2 {
		t.Fatalf("expected 2 warnings from Status, got %v", statusRes.Warnings)
	}

	// Once files reference AGENTS.md, warnings disappear.
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("@AGENTS.md\n# Custom\n"), 0o644); err != nil {
		t.Fatalf("update CLAUDE.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "GEMINI.md"), []byte("@./AGENTS.md\n# Custom\n"), 0o644); err != nil {
		t.Fatalf("update GEMINI.md: %v", err)
	}
	cleanStatus, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if len(cleanStatus.Warnings) != 0 {
		t.Fatalf("expected 0 warnings once AGENTS.md is referenced, got %v", cleanStatus.Warnings)
	}
}
