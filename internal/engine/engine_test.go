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

	if len(res.Adapters) != 12 {
		t.Fatalf("expected 12 adapters, got %v", res.Adapters)
	}

	expectedFiles := []string{
		"AGENTS.md",
		"CLAUDE.md",
		"CONVENTIONS.md",
		"GEMINI.md",
		".aider.conf.yml",
		".agents/skills/qa-quality-gates/SKILL.md",
		".agents/skills/qa-workflow-routing/SKILL.md",
		".claude/skills/qa-quality-gates/SKILL.md",
		".claude/agents/qa-planner.md",
		".claude/agents/qa-writer.md",
		".claude/agents/qa-refactor.md",
		".claude/agents/qa-review.md",
		".cursor/agents/qa-planner.md",
		".cursor/agents/qa-writer.md",
		".cursor/agents/qa-refactor.md",
		".cursor/agents/qa-review.md",
		".github/copilot-instructions.md",
		".github/agents/qa-planner.agent.md",
		".github/agents/qa-writer.agent.md",
		".github/agents/qa-refactor.agent.md",
		".github/agents/qa-review.agent.md",
		".opencode/skills/qa-quality-gates/SKILL.md",
		".opencode/agents/qa-planner.md",
		".opencode/agents/qa-writer.md",
		".opencode/agents/qa-refactor.md",
		".opencode/agents/qa-review.md",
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

// A fresh repository does NOT get the detected preset installed — detection
// only suggests: the result reports the suggestion and evidence, but the
// ai-overlay default is installed and no starter files land. Installing the
// detected preset requires an explicit Preset.
func TestInitDetectsPresetFromStack(t *testing.T) {
	dir := t.TempDir()
	writeStackFile(t, dir, "package.json", `{"devDependencies":{"vitest":"^3.1.0"}}`)

	res, err := engine.Init(engine.InitOptions{Dir: dir, Adapters: []string{"agy"}, QakitVersion: "0.6.2", DetectPreset: true})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if res.Preset != "ai-overlay" || !res.Detected || res.Detection == nil || res.Detection.Preset != "vitest" {
		t.Fatalf("expected an ai-overlay install with a vitest suggestion, got %+v (detection %+v)", res, res.Detection)
	}
	if _, err := os.Stat(filepath.Join(dir, "vitest.config.ts")); !os.IsNotExist(err) {
		t.Fatalf("detected preset must not install starter files, vitest.config.ts exists (stat err %v)", err)
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if m.Preset != "ai-overlay" {
		t.Fatalf("expected the manifest to record ai-overlay, got %q", m.Preset)
	}

	// Explicitly asking for the detected preset installs it.
	res, err = engine.Init(engine.InitOptions{Dir: dir, Preset: "vitest", Adapters: []string{"agy"}, QakitVersion: "0.6.2", DetectPreset: true})
	if err != nil {
		t.Fatalf("Init with explicit preset failed: %v", err)
	}
	if res.Preset != "vitest" || res.Detected {
		t.Fatalf("expected an explicit vitest install (not 'detected'), got %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "vitest.config.ts")); err != nil {
		t.Fatalf("expected the vitest starter files to be written: %v", err)
	}
}

// Detection is opt-in at the engine level: callers that do not ask for it keep
// the historical ai-overlay default.
func TestInitWithoutDetectKeepsAIOverlay(t *testing.T) {
	dir := t.TempDir()
	writeStackFile(t, dir, "go.mod", "module example.com/acme\n")

	res, err := engine.Init(engine.InitOptions{Dir: dir, Adapters: []string{"agy"}, QakitVersion: "0.6.2"})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if res.Preset != "ai-overlay" || res.Detected || res.Detection != nil {
		t.Fatalf("expected the ai-overlay default without detection, got %+v", res)
	}
}

// An explicit --preset always wins, and re-init keeps the manifest preset even
// when the stack files now suggest another one.
func TestInitExplicitPresetAndManifestBeatDetection(t *testing.T) {
	dir := t.TempDir()
	writeStackFile(t, dir, "go.mod", "module example.com/acme\n")

	res, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "api-only", Adapters: []string{"agy"}, QakitVersion: "0.6.2", DetectPreset: true})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if res.Preset != "api-only" || res.Detected {
		t.Fatalf("explicit preset must win over detection, got %+v", res)
	}

	// Now initialize ai-overlay, add a Go module (already there) and re-init
	// with detection enabled: the recorded preset must be preserved.
	other := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: other, Preset: "ai-overlay", Adapters: []string{"agy"}, QakitVersion: "0.6.2"}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	writeStackFile(t, other, "go.mod", "module example.com/acme\n")
	res, err = engine.Init(engine.InitOptions{Dir: other, Adapters: []string{"agy"}, QakitVersion: "0.6.2", DetectPreset: true})
	if err != nil {
		t.Fatalf("re-init failed: %v", err)
	}
	if res.Preset != "ai-overlay" || res.Detected {
		t.Fatalf("re-init must keep the manifest preset, got %+v", res)
	}
}

// writeStackFile creates rel inside dir with content, creating parents.
func writeStackFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}
