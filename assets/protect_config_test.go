package assets

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProtectQAConfigHook(t *testing.T) {
	t.Parallel()
	bash, err := exec.LookPath("bash")
	if err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (bash not on PATH); hook script tested on Linux/macOS/Git Bash CI"
		t.Skipf("bash not available: %v", err)
	}
	script, err := FS.ReadFile("modules/hooks/managed/.claude/hooks/protect-qa-config.sh")
	if err != nil {
		t.Fatalf("read embedded protect-qa-config.sh: %v", err)
	}

	// Place script in its real repo layout (.claude/hooks/protect-qa-config.sh)
	// so REPO_ROOT resolution from dirname "$0" works identically to production.
	dir := t.TempDir()
	scriptPath := filepath.Join(dir, ".claude", "hooks", "protect-qa-config.sh")
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o755); err != nil {
		t.Fatalf("mkdir hooks dir: %v", err)
	}
	if err := os.WriteFile(scriptPath, script, 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	// Create existing protected (including hook configs/scripts) and non-protected files.
	for _, rel := range []string{
		".qakit.json",
		".qakit.audit-baseline.json",
		"biome.json",
		".golangci.yml",
		".claude/settings.json",
		".agents/hooks.json",
		".github/hooks/qakit.json",
		"src/app.ts",
	} {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte("{}\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	runHookInDir := func(cwd, payload string, extraEnv ...string) (int, string, string) {
		cmd := exec.Command(bash, scriptPath)
		cmd.Dir = cwd
		cmd.Stdin = strings.NewReader(payload)
		cmd.Env = append(os.Environ(), extraEnv...)
		var stdout, stderr strings.Builder
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		code := 0
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				code = ee.ExitCode()
			} else {
				t.Fatalf("exec hook: %v", err)
			}
		}
		return code, stdout.String(), stderr.String()
	}

	// Existing protected files (configs + hooks themselves) must be blocked (exit 2).
	for _, rel := range []string{
		".qakit.json",
		".qakit.audit-baseline.json",
		"biome.json",
		".golangci.yml",
		".claude/settings.json",
		".agents/hooks.json",
		".github/hooks/qakit.json",
		".claude/hooks/protect-qa-config.sh",
	} {
		code, _, stderr := runHookInDir(dir, `{"tool_name":"Edit","tool_input":{"file_path":"`+rel+`"}}`, "CLAUDE_PROJECT_DIR="+dir)
		if code != 2 || !strings.Contains(stderr, "CONFIG PROTECTION") {
			t.Fatalf("expected block (exit 2) for %s, got code=%d stderr=%q", rel, code, stderr)
		}
	}

	// Regression: QAKIT_HOOK_CLIENT=copilot MUST win even if the payload also
	// contains "hookEventName" (must exit 2 with Copilot JSON, never exit 0).
	code, stdout, _ := runHookInDir(dir, `{"hookEventName":"preToolUse","toolName":"edit","toolArgs":"{\"file_path\":\".qakit.json\"}"}`, "QAKIT_HOOK_CLIENT=copilot")
	if code != 2 || !strings.Contains(stdout, `"permissionDecision":"deny"`) {
		t.Fatalf("expected copilot deny JSON + exit 2 even with hookEventName, got code=%d stdout=%q", code, stdout)
	}

	// Regression: Antigravity executes hooks with cwd=.agents/ and no
	// CLAUDE_PROJECT_DIR; a relative Path ".qakit.json" must still resolve
	// against REPO_ROOT and be denied.
	agentsDir := filepath.Join(dir, ".agents")
	code, stdout, _ = runHookInDir(agentsDir, `{"hookEventName":"PreToolUse","toolCall":{"name":"edit_file","args":{"Path":".qakit.json"}}}`, "QAKIT_HOOK_CLIENT=agy")
	if code != 0 || !strings.Contains(stdout, `"decision":"deny"`) {
		t.Fatalf("expected antigravity deny JSON from cwd=.agents/ with relative Path, got code=%d stdout=%q", code, stdout)
	}

	// First-time creation of a non-existent protected file stays allowed.
	if code, _, stderr := runHookInDir(dir, `{"tool_name":"Write","tool_input":{"file_path":"ruff.toml"}}`, "CLAUDE_PROJECT_DIR="+dir); code != 0 {
		t.Fatalf("expected allow (exit 0) for new ruff.toml, got code=%d stderr=%q", code, stderr)
	}

	// .qakit.quarantine.json is blocked even when it does not exist yet:
	// creating it would silence failing verify gates.
	if _, err := os.Stat(filepath.Join(dir, ".qakit.quarantine.json")); !os.IsNotExist(err) {
		t.Fatalf("precondition: quarantine file must not exist, stat err=%v", err)
	}
	if code, _, stderr := runHookInDir(dir, `{"tool_name":"Write","tool_input":{"file_path":".qakit.quarantine.json"}}`, "CLAUDE_PROJECT_DIR="+dir); code != 2 || !strings.Contains(stderr, "CONFIG PROTECTION") {
		t.Fatalf("expected block (exit 2) when creating .qakit.quarantine.json, got code=%d stderr=%q", code, stderr)
	}
	if code, _, stderr := runHookInDir(dir, `{"tool_name":"Write","tool_input":{"file_path":"`+filepath.ToSlash(filepath.Join(dir, "svc", ".qakit.quarantine.json"))+`"}}`, "CLAUDE_PROJECT_DIR="+dir); code != 2 {
		t.Fatalf("expected block (exit 2) for an absolute workspace quarantine path, got code=%d stderr=%q", code, stderr)
	}

	// Normal source file stays allowed.
	if code, _, stderr := runHookInDir(dir, `{"tool_name":"Edit","tool_input":{"file_path":"src/app.ts"}}`, "CLAUDE_PROJECT_DIR="+dir); code != 0 {
		t.Fatalf("expected allow (exit 0) for src/app.ts, got code=%d stderr=%q", code, stderr)
	}

	// Human overrides allow edits cleanly.
	if code, _, _ := runHookInDir(dir, `{"tool_name":"Edit","tool_input":{"file_path":".qakit.json"}}`, "CLAUDE_PROJECT_DIR="+dir, "QAKIT_CONFIG_EDIT_OK=1"); code != 0 {
		t.Fatalf("expected QAKIT_CONFIG_EDIT_OK=1 to allow edit, got code=%d", code)
	}
	if code, _, _ := runHookInDir(dir, `{"tool_name":"Edit","tool_input":{"file_path":".qakit.json"}}`, "CLAUDE_PROJECT_DIR="+dir, "QAKIT_DISABLED_HOOKS=k6-kill-switch,config-protection"); code != 0 {
		t.Fatalf("expected QAKIT_DISABLED_HOOKS to allow edit, got code=%d", code)
	}
}
