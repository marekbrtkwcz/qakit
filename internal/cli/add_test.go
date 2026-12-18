package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
)

func TestInitWebE2EAndAddUXWCAGViaCLI(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// 1. qakit init --preset web-e2e --adapters agy,claude --dir <dir> --plain
	var initOut, initErr bytes.Buffer
	initCmd := cli.NewRootCmd()
	initCmd.SetOut(&initOut)
	initCmd.SetErr(&initErr)
	initCmd.SetArgs([]string{"init", "--preset", "web-e2e", "--adapters", "agy,claude", "--dir", dir, "--plain"})
	if err := initCmd.Execute(); err != nil {
		t.Fatalf("qakit init failed: %v\nstderr: %s", err, initErr.String())
	}

	// 2. qakit add ux-wcag --dir <dir> --plain
	var addOut, addErr bytes.Buffer
	addCmd := cli.NewRootCmd()
	addCmd.SetOut(&addOut)
	addCmd.SetErr(&addErr)
	addCmd.SetArgs([]string{"add", "ux-wcag", "--dir", dir, "--plain"})
	if err := addCmd.Execute(); err != nil {
		t.Fatalf("qakit add failed: %v\nstderr: %s", err, addErr.String())
	}
	if !strings.Contains(addOut.String(), "modules=ux-wcag") {
		t.Fatalf("expected modules=ux-wcag in add output:\n%s", addOut.String())
	}

	// Verify key files exist on disk.
	for _, rel := range []string{"playwright.config.ts", "tests/smoke.spec.ts", "tests/a11y.spec.ts", ".claude/agents/qa-ux-auditor.md"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("expected %s to exist: %v", rel, err)
		}
	}

	// 3. qakit status --dir <dir> --plain exits zero and lists modules.
	var statusOut, statusErr bytes.Buffer
	statusCmd := cli.NewRootCmd()
	statusCmd.SetOut(&statusOut)
	statusCmd.SetErr(&statusErr)
	statusCmd.SetArgs([]string{"status", "--dir", dir, "--plain"})
	if err := statusCmd.Execute(); err != nil {
		t.Fatalf("qakit status failed: %v\nstdout: %s\nstderr: %s", err, statusOut.String(), statusErr.String())
	}
	if !strings.Contains(statusOut.String(), "preset=web-e2e modules=ux-wcag") {
		t.Fatalf("expected preset and modules in status header:\n%s", statusOut.String())
	}
}
