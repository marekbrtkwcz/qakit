package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func TestStatusCmdCleanExitsZero(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	var stdout, stderr bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"status", "--dir", dir, "--plain"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("expected clean status to succeed, got error: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}

	out := stdout.String()
	if !strings.Contains(out, "qakit status preset=ai-overlay adapters=claude") {
		t.Fatalf("unexpected header in output:\n%s", out)
	}
	if !strings.Contains(out, "0 modified, 0 outdated, 0 missing") {
		t.Fatalf("expected zero drift summary in output:\n%s", out)
	}
}

func TestStatusCmdDriftReturnsErrorForCI(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	if err := os.WriteFile(filepath.Join(dir, ".claude", "agents", "qa-planner.md"), []byte("# edited\n"), 0o644); err != nil {
		t.Fatalf("edit qa-planner.md: %v", err)
	}

	var stdout, stderr bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"status", "--dir", dir, "--plain"})

	err := cmd.Execute()
	if err == nil {
		t.Fatalf("expected non-nil error on drift for CI exit code")
	}

	out := stdout.String()
	if !strings.Contains(out, "modified") || !strings.Contains(out, ".claude/agents/qa-planner.md") {
		t.Fatalf("expected modified .claude/agents/qa-planner.md in output:\n%s", out)
	}
	if !strings.Contains(out, "1 modified, 0 outdated, 0 missing") {
		t.Fatalf("expected drift summary in output:\n%s", out)
	}
}
