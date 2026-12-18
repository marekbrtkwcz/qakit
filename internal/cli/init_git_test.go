package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
)

// runInitForGit executes `qakit init` with extra flags and returns stdout.
func runInitForGit(t *testing.T, args ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(append([]string{"init"}, args...))
	if err := cmd.Execute(); err != nil {
		t.Fatalf("qakit init %v failed: %v\nstdout: %s\nstderr: %s", args, err, out.String(), errOut.String())
	}
	return out.String()
}

func requireGitCLI(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="git repository init CLI tests require git on PATH"
		t.Skip("git is not installed")
	}
}

func TestInitCLICreatesGitRepositoryByDefault(t *testing.T) {
	t.Parallel()
	requireGitCLI(t)
	dir := t.TempDir()

	stdout := runInitForGit(t, "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain")
	if !strings.Contains(stdout, "Git: initialized on branch main") {
		t.Errorf("expected the Git summary in init output:\n%s", stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Fatalf("expected a .git directory: %v", err)
	}
}

func TestInitCLINoGitFlagLeavesDirectoryWithoutRepository(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	stdout := runInitForGit(t, "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain", "--no-git")
	if strings.Contains(stdout, "Git:") {
		t.Errorf("--no-git must not report a Git step:\n%s", stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		t.Fatal("--no-git still created a repository")
	}
}

func TestInitCLIDryRunPlansGitWithoutCreatingIt(t *testing.T) {
	t.Parallel()
	requireGitCLI(t)
	dir := t.TempDir()

	stdout := runInitForGit(t, "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--plain", "--dry-run")
	if !strings.Contains(stdout, "dry-run: would run git init -b main") {
		t.Errorf("expected the planned Git step in dry-run output:\n%s", stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		t.Fatal("dry-run created a repository")
	}
}

func TestInitCLIJSONReportsGitObject(t *testing.T) {
	t.Parallel()
	requireGitCLI(t)
	dir := t.TempDir()

	stdout := runInitForGit(t, "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--json")
	var payload struct {
		Git *struct {
			Initialized bool   `json:"initialized"`
			Branch      string `json:"branch"`
			Commit      string `json:"commit"`
			Files       int    `json:"files"`
		} `json:"git"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("init --json is not valid JSON: %v\n%s", err, stdout)
	}
	if payload.Git == nil || !payload.Git.Initialized {
		t.Fatalf("expected git.initialized in --json output:\n%s", stdout)
	}
	if payload.Git.Branch != "main" || payload.Git.Commit == "" || payload.Git.Files == 0 {
		t.Errorf("incomplete git object: %+v", *payload.Git)
	}
}

func TestInitCLIJSONOmitsGitWithNoGit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	stdout := runInitForGit(t, "--preset", "ai-overlay", "--adapters", "agy", "--dir", dir, "--json", "--no-git")
	if strings.Contains(stdout, `"git"`) {
		t.Errorf("--no-git must not report a git object in --json:\n%s", stdout)
	}
}
