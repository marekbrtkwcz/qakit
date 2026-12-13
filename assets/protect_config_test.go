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
	bash, err := exec.LookPath("bash")
	if err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (bash not on PATH); hook script tested on Linux/macOS/Git Bash CI"
		t.Skipf("bash not available: %v", err)
	}
	script, err := FS.ReadFile("modules/hooks/managed/.claude/hooks/protect-qa-config.sh")
	if err != nil {
		t.Fatalf("read embedded protect-qa-config.sh: %v", err)
	}

	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "protect-qa-config.sh")
	if err := os.WriteFile(scriptPath, script, 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	// Create existing protected and non-protected files.
	for _, rel := range []string{".qakit.json", ".qakit.audit-baseline.json", "biome.json", ".golangci.yml", "src/app.ts"} {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte("{}\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	runHook := func(payload string, extraEnv ...string) (int, string, string) {
		cmd := exec.Command(bash, scriptPath)
		cmd.Stdin = strings.NewReader(payload)
		cmd.Env = append(os.Environ(), "CLAUDE_PROJECT_DIR="+dir)
		cmd.Env = append(cmd.Env, extraEnv...)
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

	// Existing protected files must be blocked (exit 2).
	for _, rel := range []string{".qakit.json", ".qakit.audit-baseline.json", "biome.json", ".golangci.yml"} {
		code, _, stderr := runHook(`{"tool_name":"Edit","tool_input":{"file_path":"` + rel + `"}}`)
		if code != 2 || !strings.Contains(stderr, "CONFIG PROTECTION") {
			t.Fatalf("expected block (exit 2) for %s, got code=%d stderr=%q", rel, code, stderr)
		}
	}

	// Copilot payload must also emit JSON permissionDecision: "deny".
	code, stdout, _ := runHook(`{"toolName":"edit","toolArgs":"{\"file_path\":\".qakit.json\"}"}`, "QAKIT_HOOK_CLIENT=copilot")
	if code != 2 || !strings.Contains(stdout, `"permissionDecision":"deny"`) {
		t.Fatalf("expected copilot deny JSON, got code=%d stdout=%q", code, stdout)
	}

	// Antigravity payload must emit protojson {"decision":"deny","reason":"..."} and exit 0.
	code, stdout, _ = runHook(`{"hookEventName":"PreToolUse","toolCall":{"name":"edit_file","args":{"Path":"`+filepath.ToSlash(filepath.Join(dir, ".qakit.json"))+`"}}}`, "QAKIT_HOOK_CLIENT=agy")
	if code != 0 || !strings.Contains(stdout, `"decision":"deny"`) {
		t.Fatalf("expected antigravity deny JSON (exit 0), got code=%d stdout=%q", code, stdout)
	}

	// First-time creation of a non-existent protected file stays allowed.
	if code, _, stderr := runHook(`{"tool_name":"Write","tool_input":{"file_path":"ruff.toml"}}`); code != 0 {
		t.Fatalf("expected allow (exit 0) for new ruff.toml, got code=%d stderr=%q", code, stderr)
	}

	// Normal source file stays allowed.
	if code, _, stderr := runHook(`{"tool_name":"Edit","tool_input":{"file_path":"src/app.ts"}}`); code != 0 {
		t.Fatalf("expected allow (exit 0) for src/app.ts, got code=%d stderr=%q", code, stderr)
	}

	// Human overrides allow edits cleanly.
	if code, _, _ := runHook(`{"tool_name":"Edit","tool_input":{"file_path":".qakit.json"}}`, "QAKIT_CONFIG_EDIT_OK=1"); code != 0 {
		t.Fatalf("expected QAKIT_CONFIG_EDIT_OK=1 to allow edit, got code=%d", code)
	}
	if code, _, _ := runHook(`{"tool_name":"Edit","tool_input":{"file_path":".qakit.json"}}`, "QAKIT_DISABLED_HOOKS=k6-kill-switch,config-protection"); code != 0 {
		t.Fatalf("expected QAKIT_DISABLED_HOOKS to allow edit, got code=%d", code)
	}
}
