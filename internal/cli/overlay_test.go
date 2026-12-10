package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
)

func runQakit(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errBuf bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	err = cmd.Execute()
	return out.String(), errBuf.String(), err
}

// writeLocalOverlay creates skills/<name>/SKILL.md inside a temp overlay dir.
func writeLocalOverlay(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "skills", name)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("mkdir overlay skill: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatalf("write overlay skill: %v", err)
	}
	return dir
}

func TestOverlayUpdateCommandIsRegistered(t *testing.T) {
	stdout, _, err := runQakit(t, "overlay", "update", "--help")
	if err != nil {
		t.Fatalf("overlay update --help failed: %v", err)
	}
	if !strings.Contains(stdout, "qakit overlay update") || !strings.Contains(stdout, "--dir") {
		t.Fatalf("unexpected help output:\n%s", stdout)
	}
}

func TestOverlayUpdateWithoutOverlayErrors(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := runQakit(t, "init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	_, _, err := runQakit(t, "overlay", "update", "--dir", dir, "--plain")
	if err == nil || !strings.Contains(err.Error(), "no overlay configured") {
		t.Fatalf("expected a 'no overlay configured' error, got %v", err)
	}
}

func TestOverlayUpdateLocalOverlayViaCLI(t *testing.T) {
	overlayDir := writeLocalOverlay(t, "team-local", "---\nname: team-local\ndescription: Local.\n---\n\n# Local v1\n")
	repoDir := t.TempDir()
	if _, stderr, err := runQakit(t, "init", "--preset", "ai-overlay", "--adapters", "agy", "--overlay", overlayDir, "--dir", repoDir, "--plain"); err != nil {
		t.Fatalf("init failed: %v (stderr %s)", err, stderr)
	}

	// Edit the local overlay, then update through the CLI.
	if err := os.WriteFile(filepath.Join(overlayDir, "skills", "team-local", "SKILL.md"),
		[]byte("---\nname: team-local\ndescription: Local.\n---\n\n# Local v2\n"), 0o644); err != nil {
		t.Fatalf("rewrite overlay skill: %v", err)
	}

	stdout, stderr, err := runQakit(t, "overlay", "update", "--dir", repoDir, "--plain")
	if err != nil {
		t.Fatalf("overlay update failed: %v (stderr %s)", err, stderr)
	}
	if !strings.Contains(stdout, "local directory") {
		t.Fatalf("expected a local-overlay message, got:\n%s", stdout)
	}
	skill, err := os.ReadFile(filepath.Join(repoDir, ".agents", "skills", "team-local", "SKILL.md"))
	if err != nil {
		t.Fatalf("read re-synced skill: %v", err)
	}
	if !strings.Contains(string(skill), "Local v2") {
		t.Fatalf("expected re-applied overlay content, got:\n%s", skill)
	}
}

func TestOverlayUpdateJSONOutput(t *testing.T) {
	overlayDir := writeLocalOverlay(t, "team-json", "---\nname: team-json\ndescription: Local.\n---\n\n# JSON\n")
	repoDir := t.TempDir()
	if _, _, err := runQakit(t, "init", "--preset", "ai-overlay", "--adapters", "agy", "--overlay", overlayDir, "--dir", repoDir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	stdout, stderr, err := runQakit(t, "overlay", "update", "--dir", repoDir, "--json")
	if err != nil {
		t.Fatalf("overlay update --json failed: %v (stderr %s)", err, stderr)
	}
	var payload struct {
		Dir     string `json:"dir"`
		Source  string `json:"source"`
		Local   bool   `json:"local"`
		Changed bool   `json:"changed"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON output %q: %v", stdout, err)
	}
	if payload.Source != overlayDir || !payload.Local || payload.Changed {
		t.Fatalf("unexpected JSON payload: %+v", payload)
	}
}
