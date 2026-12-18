package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func runCLI(args ...string) (string, string, error) {
	var stdout, stderr bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func TestCLIListRemoveDiffAndJSON(t *testing.T) {
	t.Parallel()
	// 1. qakit list --json
	listOut, _, err := runCLI("list", "--json")
	if err != nil {
		t.Fatalf("list --json failed: %v", err)
	}
	var listRes engine.ListResult
	if err := json.Unmarshal([]byte(listOut), &listRes); err != nil {
		t.Fatalf("unmarshal list JSON: %v\nraw:\n%s", err, listOut)
	}
	if len(listRes.Presets) < 4 || len(listRes.Modules) < 3 || len(listRes.Adapters) < 5 {
		t.Fatalf("unexpected list result: %+v", listRes)
	}

	dir := t.TempDir()

	// 2. qakit init --json
	initOut, _, err := runCLI("init", "--preset", "web-e2e", "--adapters", "agy,claude", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("init --json failed: %v", err)
	}
	var initRes engine.InitResult
	if err := json.Unmarshal([]byte(initOut), &initRes); err != nil {
		t.Fatalf("unmarshal init JSON: %v\nraw:\n%s", err, initOut)
	}
	if initRes.Preset != "web-e2e" {
		t.Fatalf("expected preset web-e2e, got %q", initRes.Preset)
	}

	// 3. qakit add --json
	addOut, _, err := runCLI("add", "ux-wcag", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("add --json failed: %v", err)
	}
	var addRes engine.AddResult
	if err := json.Unmarshal([]byte(addOut), &addRes); err != nil {
		t.Fatalf("unmarshal add JSON: %v\nraw:\n%s", err, addOut)
	}
	if len(addRes.AddedModules) != 1 || addRes.AddedModules[0] != "ux-wcag" {
		t.Fatalf("expected addedModules [ux-wcag], got %v", addRes.AddedModules)
	}

	// 4. Modify managed .claude/agents/qa-planner.md -> status --json returns valid JSON AND non-zero error, diff --json reports it.
	if err := os.WriteFile(filepath.Join(dir, ".claude", "agents", "qa-planner.md"), []byte("# changed planner\n"), 0o644); err != nil {
		t.Fatalf("edit qa-planner.md: %v", err)
	}

	statusOut, _, err := runCLI("status", "--dir", dir, "--json")
	if err == nil {
		t.Fatalf("expected non-nil error on drifted status --json")
	}
	var statusRes engine.StatusResult
	if err := json.Unmarshal([]byte(statusOut), &statusRes); err != nil {
		t.Fatalf("unmarshal status JSON: %v\nraw:\n%s", err, statusOut)
	}
	if statusRes.Modified != 1 {
		t.Fatalf("expected 1 modified file in status JSON, got %+v", statusRes)
	}

	diffOut, _, err := runCLI("diff", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("diff --json failed: %v", err)
	}
	var diffRes engine.DiffResult
	if err := json.Unmarshal([]byte(diffOut), &diffRes); err != nil {
		t.Fatalf("unmarshal diff JSON: %v\nraw:\n%s", err, diffOut)
	}
	if len(diffRes.Entries) != 1 || diffRes.Entries[0].Path != ".claude/agents/qa-planner.md" {
		t.Fatalf("expected .claude/agents/qa-planner.md in diff JSON, got %+v", diffRes.Entries)
	}

	// 5. qakit remove --json (the drifted managed file is a conflict -> exit 3,
	//    but the JSON result is still printed first).
	removeOut, _, err := runCLI("remove", "ux-wcag", "--dir", dir, "--json")
	if err == nil {
		t.Fatal("expected conflict error from remove --json")
	}
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeConflicts {
		t.Fatalf("expected remove --json conflicts exit code %d, got %d (%v)", cli.ExitCodeConflicts, code, err)
	}
	var removeRes engine.RemoveResult
	if err := json.Unmarshal([]byte(removeOut), &removeRes); err != nil {
		t.Fatalf("unmarshal remove JSON: %v\nraw:\n%s", err, removeOut)
	}
	if len(removeRes.RemovedModules) != 1 || removeRes.RemovedModules[0] != "ux-wcag" {
		t.Fatalf("expected removedModules [ux-wcag], got %v", removeRes.RemovedModules)
	}

	// 6. qakit sync --force --json reconciles CLAUDE.md cleanly.
	syncOut, _, err := runCLI("sync", "--dir", dir, "--force", "--json")
	if err != nil {
		t.Fatalf("sync --json failed: %v", err)
	}
	var syncRes engine.SyncResult
	if err := json.Unmarshal([]byte(syncOut), &syncRes); err != nil {
		t.Fatalf("unmarshal sync JSON: %v\nraw:\n%s", err, syncOut)
	}
	if syncRes.Conflicts != 0 {
		t.Fatalf("expected 0 conflicts after sync --force, got %d", syncRes.Conflicts)
	}
}

// Regression: re-running `qakit init --adapters claude` in a web-e2e repository
// (no --preset) must inherit the preset from .qakit.json instead of silently
// switching to ai-overlay and deleting the web-e2e skill.
func TestCLIReinitInheritsPresetFromManifest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	if _, _, err := runCLI("init", "--preset", "web-e2e", "--adapters", "agy", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("init web-e2e failed: %v", err)
	}

	initOut, _, err := runCLI("init", "--adapters", "claude", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("re-init without --preset failed: %v", err)
	}
	var res engine.InitResult
	if err := json.Unmarshal([]byte(initOut), &res); err != nil {
		t.Fatalf("unmarshal init JSON: %v\nraw:\n%s", err, initOut)
	}
	if res.Preset != "web-e2e" {
		t.Fatalf("expected preset inherited from manifest, got %q", res.Preset)
	}
	if len(res.Adapters) != 1 || res.Adapters[0] != "claude" {
		t.Fatalf("expected explicitly requested adapters [claude], got %v", res.Adapters)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude", "skills", "qa-web-e2e", "SKILL.md")); err != nil {
		t.Fatalf("expected web-e2e skill under the requested claude adapter: %v", err)
	}
}

// Exit codes must be distinguishable in CI: 2 for drift, 3 for sync conflicts,
// 1 for runtime errors.
func TestCLIExitCodes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// Clean status exits 0.
	if _, _, err := runCLI("status", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("clean status should exit 0, got: %v", err)
	}

	// Drift exits 2.
	if err := os.WriteFile(filepath.Join(dir, ".agents", "skills", "qa-quality-gates", "SKILL.md"), []byte("# edited\n"), 0o644); err != nil {
		t.Fatalf("seed drift: %v", err)
	}
	_, _, err := runCLI("status", "--dir", dir, "--plain")
	if err == nil {
		t.Fatal("expected drift error from status")
	}
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeDrift {
		t.Fatalf("expected drift exit code %d, got %d", cli.ExitCodeDrift, code)
	}

	// Sync with conflicts exits 3 (edited managed file is skipped).
	_, _, err = runCLI("sync", "--dir", dir, "--plain")
	if err == nil {
		t.Fatal("expected conflict error from sync")
	}
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeConflicts {
		t.Fatalf("expected conflicts exit code %d, got %d", cli.ExitCodeConflicts, code)
	}

	// Sync --json with conflicts must exit 3 too, not 0 behind a green JSON blob.
	if err := os.WriteFile(filepath.Join(dir, ".agents", "skills", "qa-quality-gates", "SKILL.md"), []byte("# edited again\n"), 0o644); err != nil {
		t.Fatalf("seed drift: %v", err)
	}
	_, _, err = runCLI("sync", "--dir", dir, "--json")
	if err == nil {
		t.Fatal("expected conflict error from sync --json")
	}
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeConflicts {
		t.Fatalf("expected sync --json conflicts exit code %d, got %d", cli.ExitCodeConflicts, code)
	}

	// Init with conflicts exits 3 as well (exit.go documents init like sync).
	if _, _, err = runCLI("init", "--dir", dir, "--plain"); err == nil {
		t.Fatal("expected conflict error from init")
	} else if code := cli.ExitCodeOf(err); code != cli.ExitCodeConflicts {
		t.Fatalf("expected init conflicts exit code %d, got %d", cli.ExitCodeConflicts, code)
	}
	if _, _, err = runCLI("init", "--dir", dir, "--json"); err == nil {
		t.Fatal("expected conflict error from init --json")
	} else if code := cli.ExitCodeOf(err); code != cli.ExitCodeConflicts {
		t.Fatalf("expected init --json conflicts exit code %d, got %d", cli.ExitCodeConflicts, code)
	}

	// add and remove exit 3 on conflicts as well (both plain and --json).
	// Use a fresh repo per command so module state does not leak between cases.
	for _, args := range [][]string{
		{"add", "mcp-config", "--dir", dir, "--plain"},
		{"add", "mcp-config", "--dir", dir, "--json"},
	} {
		_, _, err = runCLI(args...)
		if err == nil {
			t.Fatalf("expected conflict error from %v", args)
		}
		if code := cli.ExitCodeOf(err); code != cli.ExitCodeConflicts {
			t.Fatalf("expected %v conflicts exit code %d, got %d", args, cli.ExitCodeConflicts, code)
		}
	}
	// remove exits 3 on conflicts too (fresh repo per mode: the first remove
	// already detaches the module, so the second run would be a no-op).
	for _, mode := range []string{"--plain", "--json"} {
		rd := t.TempDir()
		if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", rd, "--plain"); err != nil {
			t.Fatalf("init failed: %v", err)
		}
		if _, _, err := runCLI("add", "mcp-config", "--dir", rd, "--force", "--plain"); err != nil {
			t.Fatalf("add --force failed: %v", err)
		}
		if err := os.WriteFile(filepath.Join(rd, ".agents", "skills", "qa-writer", "SKILL.md"), []byte("# edited\n"), 0o644); err != nil {
			t.Fatalf("seed drift: %v", err)
		}
		_, _, err = runCLI("remove", "mcp-config", "--dir", rd, mode)
		if err == nil {
			t.Fatalf("expected conflict error from remove %s", mode)
		}
		if code := cli.ExitCodeOf(err); code != cli.ExitCodeConflicts {
			t.Fatalf("expected remove %s conflicts exit code %d, got %d", mode, cli.ExitCodeConflicts, code)
		}
	}

	// Sync --force resolves the conflict and exits 0.
	if _, _, err := runCLI("sync", "--dir", dir, "--force", "--plain"); err != nil {
		t.Fatalf("sync --force should exit 0, got: %v", err)
	}
	if _, _, err := runCLI("status", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("status after sync --force should exit 0, got: %v", err)
	}

	// Runtime errors exit 1.
	_, _, err = runCLI("status", "--dir", filepath.Join(dir, "does-not-exist"), "--plain")
	if err == nil {
		t.Fatal("expected error for missing manifest")
	}
	if code := cli.ExitCodeOf(err); code != 1 {
		t.Fatalf("expected exit code 1 for runtime error, got %d", code)
	}
}

// qakit verify runs the preset gates twice; a preset without gates exits 0
// with a note, and verify failure exits 4.
func TestCLIVerify(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, _, err := runCLI("init", "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain"); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	// ai-overlay has no code gates: exit 0, but the JSON must say
	// passed=false with a note (an agent must not read it as a success).
	out, _, err := runCLI("verify", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("verify on ai-overlay should exit 0, got: %v", err)
	}
	var res engine.VerifyResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("unmarshal verify JSON: %v\nraw:\n%s", err, out)
	}
	if res.Passed || res.Note == "" || res.Rounds != 0 {
		t.Fatalf("expected passed=false with note for no-gates preset, got: %+v", res)
	}

	// Plain mode must not claim "all gates green" when nothing ran.
	out, _, err = runCLI("verify", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("plain verify on ai-overlay should exit 0, got: %v", err)
	}
	if strings.Contains(out, "green") || !strings.Contains(out, "nothing was verified") {
		t.Fatalf("plain verify must not claim green without gates, got:\n%s", out)
	}

	// Missing manifest is a runtime error (exit 1).
	_, _, err = runCLI("verify", "--dir", filepath.Join(dir, "missing"), "--plain")
	if err == nil {
		t.Fatal("expected error for missing manifest")
	}
	if code := cli.ExitCodeOf(err); code != 1 {
		t.Fatalf("expected exit code 1 for runtime error, got %d", code)
	}
}
