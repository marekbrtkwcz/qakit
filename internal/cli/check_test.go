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

func TestCheckCLIUnifiedJSONSARIFAndGitHubSummary(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	sarifPath := filepath.Join(t.TempDir(), "check.sarif")
	summaryPath := filepath.Join(t.TempDir(), "step-summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", summaryPath)

	var out bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{
		"check", "--dir", dir,
		"--skip-doctor", "--skip-verify",
		"--sarif", sarifPath,
		"--github-summary",
		"--json",
	})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("qakit check failed: %v", err)
	}

	var payload engine.CheckResult
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal check JSON: %v", err)
	}
	if !payload.Passed || payload.ExitCode != 0 {
		t.Fatalf("expected clean check result, got %+v", payload)
	}

	if _, err := os.Stat(sarifPath); err != nil {
		t.Fatalf("expected combined SARIF file written: %v", err)
	}
	summaryData, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatalf("read GITHUB_STEP_SUMMARY: %v", err)
	}
	if !strings.Contains(string(summaryData), "## qakit check — PASS") {
		t.Fatalf("unexpected GITHUB_STEP_SUMMARY:\n%s", string(summaryData))
	}
}
