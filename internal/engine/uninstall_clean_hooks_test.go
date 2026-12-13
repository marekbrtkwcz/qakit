package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUninstallCleanHooksStripsClaudeEntriesAndUnsetsGitHooksPath(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Modules:  []string{"hooks", "git-hooks"},
		Adapters: []string{"claude"},
	}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	// Add a custom user hook + custom top-level key to .claude/settings.json to verify preservation.
	settingsPath := filepath.Join(dir, ".claude", "settings.json")
	custom := `{
  "customKey": true,
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Write|Edit",
        "hooks": [
          {"type": "command", "command": "bash .claude/hooks/protect-qa-config.sh"},
          {"type": "command", "command": "echo keep-me"}
        ]
      }
    ],
    "Stop": [
      {
        "hooks": [
          {"type": "command", "command": "bash .claude/hooks/run-qa-gates.sh"}
        ]
      }
    ]
  }
}
`
	if err := os.WriteFile(settingsPath, []byte(custom), 0o644); err != nil {
		t.Fatalf("write settings.json: %v", err)
	}

	// Initialize git repo and set core.hooksPath=.githooks.
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "core.hooksPath", ".githooks"},
	} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	res, err := Uninstall(UninstallOptions{Dir: dir, CleanHooks: true})
	if err != nil {
		t.Fatalf("Uninstall --clean-hooks: %v", err)
	}
	if len(res.HooksCleaned) != 2 {
		t.Fatalf("expected 2 hook cleanups, got %v", res.HooksCleaned)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("expected zero remaining cleanup warnings, got %v", res.Warnings)
	}

	after, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings.json: %v", err)
	}
	text := string(after)
	if strings.Contains(text, ".claude/hooks/") {
		t.Fatalf("expected qakit hooks removed from settings.json:\n%s", text)
	}
	if !strings.Contains(text, "echo keep-me") || !strings.Contains(text, `"customKey": true`) {
		t.Fatalf("expected user hook and customKey preserved:\n%s", text)
	}

	out, err := exec.Command("git", "-C", dir, "config", "--get", "core.hooksPath").Output()
	if err == nil && strings.TrimSpace(string(out)) != "" {
		t.Fatalf("expected core.hooksPath unset, still %q", string(out))
	}
}
