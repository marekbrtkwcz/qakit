package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func TestUninstallCLIConflictExitCodeAndJSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"claude"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	// Dry-run --json exits 0 and emits valid JSON.
	var out bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"uninstall", "--dir", dir, "--dry-run", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("uninstall --dry-run --json failed: %v", err)
	}
	var dryPayload engine.UninstallResult
	if err := json.Unmarshal(out.Bytes(), &dryPayload); err != nil {
		t.Fatalf("unmarshal dry-run JSON: %v (raw=%s)", err, out.String())
	}
	if !dryPayload.DryRun || dryPayload.ManifestRemoved {
		t.Fatalf("unexpected dry-run JSON: %+v", dryPayload)
	}

	// Locally edit a managed file -> CLI must return ExitCodeConflicts (3) with JSON payload.
	edited := filepath.Join(dir, ".claude", "agents", "qa-planner.md")
	if err := os.WriteFile(edited, []byte("custom edit\n"), 0o644); err != nil {
		t.Fatalf("edit: %v", err)
	}
	out.Reset()
	cmd = cli.NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"uninstall", "--dir", dir, "--json"})
	err := cmd.Execute()
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeConflicts {
		t.Fatalf("expected exit code %d on conflict, got %d (err=%v)", cli.ExitCodeConflicts, code, err)
	}
	var conflictPayload engine.UninstallResult
	if err := json.Unmarshal(out.Bytes(), &conflictPayload); err != nil {
		t.Fatalf("unmarshal conflict JSON: %v", err)
	}
	if conflictPayload.Conflicts != 1 || conflictPayload.ManifestRemoved {
		t.Fatalf("unexpected conflict JSON: %+v", conflictPayload)
	}

	// Re-run with --force --json -> exits 0 and removes manifest.
	out.Reset()
	cmd = cli.NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"uninstall", "--dir", dir, "--force", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("uninstall --force --json failed: %v", err)
	}
	var forcePayload engine.UninstallResult
	if err := json.Unmarshal(out.Bytes(), &forcePayload); err != nil {
		t.Fatalf("unmarshal force JSON: %v", err)
	}
	if forcePayload.Conflicts != 0 || !forcePayload.ManifestRemoved {
		t.Fatalf("unexpected force JSON: %+v", forcePayload)
	}
}
