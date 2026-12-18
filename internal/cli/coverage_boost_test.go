package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

// TestListCommandPlainOutput verifies that `qakit list --plain` emits
// ASCII-only section headers and entries without emoji.
func TestListCommandPlainOutput(t *testing.T) {
	t.Parallel()
	stdout, _, err := runCLI("list", "--plain")
	if err != nil {
		t.Fatalf("list --plain failed: %v", err)
	}
	if !strings.Contains(stdout, "Presets:") {
		t.Errorf("missing Presets section:\n%s", stdout)
	}
	if !strings.Contains(stdout, "Modules (qakit add <module>):") {
		t.Errorf("missing Modules section:\n%s", stdout)
	}
	if !strings.Contains(stdout, "Adapters (--adapters):") {
		t.Errorf("missing Adapters section:\n%s", stdout)
	}
	// Plain mode must not contain emoji headers.
	for _, emoji := range []string{"📦", "🧩", "🔌"} {
		if strings.Contains(stdout, emoji) {
			t.Errorf("plain output contains emoji %q:\n%s", emoji, stdout)
		}
	}
}

// TestListCommandJSON verifies the JSON output shape of `qakit list --json`.
func TestListCommandJSON(t *testing.T) {
	t.Parallel()
	stdout, _, err := runCLI("list", "--json")
	if err != nil {
		t.Fatalf("list --json failed: %v", err)
	}
	var res engine.ListResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if len(res.Presets) == 0 || len(res.Modules) == 0 || len(res.Adapters) == 0 {
		t.Fatalf("expected non-empty presets, modules, adapters: %+v", res)
	}
}

// TestDiffCommandNoDrift verifies that `qakit diff --plain` on a clean repo
// reports no drift.
func TestDiffCommandNoDrift(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	stdout, _, err := runCLI("diff", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("diff --plain failed: %v", err)
	}
	if !strings.Contains(stdout, "No drift detected") {
		t.Fatalf("expected 'No drift detected', got:\n%s", stdout)
	}
}

// TestDiffCommandWithDrift verifies that `qakit diff --plain` shows drift
// when a managed file is modified.
func TestDiffCommandWithDrift(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	// Modify a managed skill file.
	skillPath := filepath.Join(dir, ".agents", "skills", "qa-planner", "SKILL.md")
	if err := os.WriteFile(skillPath, []byte("# tampered\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _, err := runCLI("diff", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("diff --plain with drift failed: %v", err)
	}
	if !strings.Contains(stdout, "SKILL.md") {
		t.Fatalf("expected diff output to mention SKILL.md:\n%s", stdout)
	}
	if !strings.Contains(stdout, "MODIFIED") && !strings.Contains(stdout, "modified") {
		t.Fatalf("expected MODIFIED state in diff output:\n%s", stdout)
	}
}

// TestDiffCommandJSON verifies `qakit diff --json` output shape.
func TestDiffCommandJSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	stdout, _, err := runCLI("diff", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("diff --json failed: %v", err)
	}
	var res engine.DiffResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if res.Preset != "ai-overlay" {
		t.Fatalf("expected preset ai-overlay, got %q", res.Preset)
	}
}

// TestOverlayStatusLocalOverlay verifies `qakit overlay status --plain`
// for a local (non-git) overlay reports the local directory message.
func TestOverlayStatusLocalOverlay(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	overlayDir := writeLocalOverlay(t, "team-local", "---\nname: team-local\ndescription: local.\n---\n")
	if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--overlay", overlayDir, "--plain"); err != nil {
		t.Fatalf("init with local overlay failed: %v", err)
	}
	stdout, _, err := runCLI("overlay", "status", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("overlay status failed: %v", err)
	}
	if !strings.Contains(stdout, "local directory") {
		t.Fatalf("expected 'local directory' in output:\n%s", stdout)
	}
}

// TestOverlayStatusJSON verifies `qakit overlay status --json` output.
func TestOverlayStatusJSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	overlayDir := writeLocalOverlay(t, "team-json", "---\nname: team-json\ndescription: local.\n---\n")
	if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--overlay", overlayDir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	stdout, _, err := runCLI("overlay", "status", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("overlay status --json failed: %v", err)
	}
	var res engine.OverlayStatusResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if !res.Local {
		t.Fatalf("expected Local=true for local overlay, got false")
	}
}

// TestOverlayUpdateAlreadyUpToDate verifies the "up to date" path of
// `qakit overlay update` for a local overlay.
func TestOverlayUpdateLocalPlain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	overlayDir := writeLocalOverlay(t, "team-upd", "---\nname: team-upd\ndescription: local.\n---\n")
	if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--overlay", overlayDir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	stdout, _, err := runCLI("overlay", "update", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("overlay update failed: %v", err)
	}
	if !strings.Contains(stdout, "local directory") {
		t.Fatalf("expected local directory message, got:\n%s", stdout)
	}
}

// TestStatusCommandPlain verifies `qakit status --plain` on a clean repo.
func TestStatusCommandPlainClean(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	stdout, _, err := runCLI("status", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("status --plain failed: %v", err)
	}
	if !strings.Contains(stdout, "ok") {
		t.Fatalf("expected 'ok' status in output:\n%s", stdout)
	}
}

// TestStatusCommandJSON verifies `qakit status --json` output shape.
func TestStatusCommandJSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	stdout, _, err := runCLI("status", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("status --json failed: %v", err)
	}
	var res engine.StatusResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if res.Preset != "ai-overlay" {
		t.Fatalf("expected preset ai-overlay, got %q", res.Preset)
	}
}
