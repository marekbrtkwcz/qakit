package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestInitAllAdaptersCreatesDeduplicatedFilesAndManifest(t *testing.T) {
	dir := t.TempDir()

	res, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"all"},
		QakitVersion: "0.1.0",
	})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	if len(res.Adapters) != 6 {
		t.Fatalf("expected 6 adapters, got %v", res.Adapters)
	}

	expectedFiles := []string{
		"AGENTS.md",
		"CLAUDE.md",
		"GEMINI.md",
		".agents/skills/qa-quality-gates/SKILL.md",
		".agents/skills/qa-workflow-routing/SKILL.md",
		".claude/skills/qa-quality-gates/SKILL.md",
		".claude/agents/qa-planner.md",
		".claude/agents/qa-writer.md",
		".claude/agents/qa-refactor.md",
		".claude/agents/qa-review.md",
		".github/copilot-instructions.md",
		".github/agents/qa-planner.agent.md",
		".github/agents/qa-writer.agent.md",
		".github/agents/qa-refactor.agent.md",
		".github/agents/qa-review.agent.md",
		".vibe/agents/qa-planner.toml",
		".vibe/prompts/qa-planner.md",
	}
	for _, rel := range expectedFiles {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if _, err := os.Stat(full); err != nil {
			t.Errorf("expected %s to exist: %v", rel, err)
		}
	}

	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("manifest.Load failed: %v", err)
	}
	if m.Preset != "ai-overlay" {
		t.Errorf("expected preset ai-overlay, got %q", m.Preset)
	}
	if entry, ok := m.Files["AGENTS.md"]; !ok || entry.Managed {
		t.Errorf("expected AGENTS.md to be tracked as managed=false, got %+v (ok=%v)", entry, ok)
	}
	if entry, ok := m.Files["CLAUDE.md"]; !ok || entry.Managed || entry.SHA256 == "" {
		t.Errorf("expected CLAUDE.md to be tracked as managed=false with SHA256, got %+v (ok=%v)", entry, ok)
	}
	if entry, ok := m.Files[".claude/agents/qa-planner.md"]; !ok || !entry.Managed || entry.SHA256 == "" {
		t.Errorf("expected .claude/agents/qa-planner.md to be tracked as managed=true with SHA256, got %+v (ok=%v)", entry, ok)
	}
}

func TestInitDryRunDoesNotWriteFiles(t *testing.T) {
	dir := t.TempDir()

	res, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude", "codex"},
		DryRun:   true,
	})
	if err != nil {
		t.Fatalf("Init dry-run failed: %v", err)
	}
	if len(res.Files) == 0 {
		t.Fatal("expected planned files in dry-run output")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no files written in dry-run, found %d entries", len(entries))
	}
}

func TestInitNeverOverwritesLocalAgentsMDEvenWithForce(t *testing.T) {
	dir := t.TempDir()
	custom := []byte("# Custom Local Rules\n")
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), custom, 0o644); err != nil {
		t.Fatalf("seed AGENTS.md: %v", err)
	}

	res, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"codex"},
		Force:    true,
	})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	if string(got) != string(custom) {
		t.Fatalf("AGENTS.md was overwritten! got %q, want %q", string(got), string(custom))
	}

	foundSkip := false
	for _, f := range res.Files {
		if f.Path == "AGENTS.md" && f.Action == engine.ActionSkipUnmanaged {
			foundSkip = true
		}
	}
	if !foundSkip {
		t.Fatalf("expected AGENTS.md action %q, got %+v", engine.ActionSkipUnmanaged, res.Files)
	}
}
