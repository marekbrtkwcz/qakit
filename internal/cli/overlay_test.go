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

func TestOverlayStatusCLILocalAndNoColorAndDoctor(t *testing.T) {
	overlayDir := writeLocalOverlay(t, "team-status", "---\nname: team-status\ndescription: Local.\n---\n\n# Status\n")
	repoDir := t.TempDir()
	if _, _, err := runQakit(t, "init", "--preset", "ai-overlay", "--adapters", "agy", "--overlay", overlayDir, "--dir", repoDir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// overlay status --plain must stay strictly ASCII.
	stdout, stderr, err := runQakit(t, "overlay", "status", "--dir", repoDir, "--plain")
	if err != nil {
		t.Fatalf("overlay status --plain failed: %v (stderr %s)", err, stderr)
	}
	if !strings.Contains(stdout, overlayDir) || strings.Contains(stdout, "—") {
		t.Fatalf("unexpected overlay status --plain output:\n%s", stdout)
	}

	// overlay status --json
	jsonOut, stderr, err := runQakit(t, "overlay", "status", "--dir", repoDir, "--json")
	if err != nil {
		t.Fatalf("overlay status --json failed: %v (stderr %s)", err, stderr)
	}
	var statusPayload struct {
		Source string `json:"source"`
		Local  bool   `json:"local"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &statusPayload); err != nil {
		t.Fatalf("invalid overlay status JSON %q: %v", jsonOut, err)
	}
	if statusPayload.Source != overlayDir || !statusPayload.Local {
		t.Fatalf("unexpected overlay status payload: %+v", statusPayload)
	}

	// NO_COLOR=1 activates plain mode without --plain.
	t.Setenv("NO_COLOR", "1")
	noColorOut, _, err := runQakit(t, "status", "--dir", repoDir)
	if err != nil {
		t.Fatalf("status with NO_COLOR=1 failed: %v", err)
	}
	if strings.ContainsAny(noColorOut, "✅⚠️❌📦🚀") {
		t.Fatalf("NO_COLOR=1 must suppress emoji, got:\n%s", noColorOut)
	}

	// qakit doctor --json with --dir
	docOut, _, err := runQakit(t, "doctor", "--dir", repoDir, "--json")
	if err != nil {
		t.Fatalf("doctor --json failed: %v", err)
	}
	var docPayload struct {
		Preset string `json:"preset"`
		Dir    string `json:"dir"`
	}
	if err := json.Unmarshal([]byte(docOut), &docPayload); err != nil {
		t.Fatalf("invalid doctor JSON %q: %v", docOut, err)
	}
	if docPayload.Preset != "ai-overlay" || docPayload.Dir != repoDir {
		t.Fatalf("unexpected doctor payload: %+v", docPayload)
	}

	// ExitCodeOf(nil) == 0 and ExitError with nil Err does not panic.
	if got := cli.ExitCodeOf(nil); got != 0 {
		t.Fatalf("ExitCodeOf(nil) = %d, want 0", got)
	}
	if got := (&cli.ExitError{Code: 2}).Error(); got != "" {
		t.Fatalf("ExitError{Err:nil}.Error() = %q, want empty", got)
	}
}
