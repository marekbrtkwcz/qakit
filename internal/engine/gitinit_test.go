package engine_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

// requireGit skips a test when git is unavailable: qakit treats a missing git
// as a normal state, so the whole feature is untestable without it.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="git repository init tests require git on PATH"
		t.Skip("git is not installed")
	}
}

// gitOut runs one git command in dir with a throwaway identity and no user or
// system configuration, so the test reads the repository qakit created rather
// than the developer's environment.
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=qakit-test", "GIT_AUTHOR_EMAIL=qakit-test@example.com",
		"GIT_COMMITTER_NAME=qakit-test", "GIT_COMMITTER_EMAIL=qakit-test@example.com",
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
	)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
	return string(out)
}

// forceIdentityMissing makes git refuse every identity it could guess from the
// Windows/Unix account, so the initial commit must either fail or use qakit's
// fallback. `user.useConfigOnly` is injected through GIT_CONFIG_COUNT, which
// git applies to any invocation regardless of the configured files.
func forceIdentityMissing(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL",
		"GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL",
	} {
		t.Setenv(key, "")
		_ = os.Unsetenv(key)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "user.useConfigOnly")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
}

func TestInitCreatesGitRepositoryWithInitialCommit(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()

	res, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
		GitInit:      true,
	})
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if res.Git == nil {
		t.Fatal("expected a git result, got nil")
	}
	if !res.Git.Initialized || res.Git.Skipped != "" {
		t.Fatalf("expected an initialized repository, got %+v", res.Git)
	}
	if res.Git.Branch != "main" {
		t.Errorf("branch = %q, want main", res.Git.Branch)
	}
	if res.Git.Commit == "" {
		t.Error("expected a short commit hash in the result")
	}
	if res.Git.Files == 0 {
		t.Error("expected committed files in the result")
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Fatalf("expected a .git directory: %v", err)
	}

	tracked := gitOut(t, dir, "ls-tree", "-r", "--name-only", "HEAD")
	for _, want := range []string{".qakit.json", "AGENTS.md"} {
		if !strings.Contains(tracked, want) {
			t.Errorf("initial commit is missing %s; tracked files:\n%s", want, tracked)
		}
	}
	// The branch name is pinned so `qakit verify --changed main` works out of
	// the box instead of failing on an unknown revision.
	if branch := strings.TrimSpace(gitOut(t, dir, "symbolic-ref", "--short", "HEAD")); branch != "main" {
		t.Errorf("HEAD branch = %q, want main", branch)
	}
}

func TestInitSkipsGitInsideExistingWorkTree(t *testing.T) {
	requireGit(t)
	outer := t.TempDir()
	gitOut(t, outer, "init", "-q", "-b", "main")
	inner := filepath.Join(outer, "nested")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	res, err := engine.Init(engine.InitOptions{
		Dir:          inner,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
		GitInit:      true,
	})
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if res.Git == nil || res.Git.Initialized {
		t.Fatalf("expected a skipped git result, got %+v", res.Git)
	}
	if !strings.Contains(res.Git.Skipped, "already inside a Git work tree") {
		t.Errorf("skipped reason = %q, want the nested-repository guard", res.Git.Skipped)
	}
	if _, err := os.Stat(filepath.Join(inner, ".git")); err == nil {
		t.Fatal("a nested repository was created inside the outer work tree")
	}
	top := strings.TrimSpace(gitOut(t, inner, "rev-parse", "--show-toplevel"))
	topInfo, topErr := os.Stat(top)
	outerInfo, outerErr := os.Stat(outer)
	if topErr != nil || outerErr != nil || !os.SameFile(topInfo, outerInfo) {
		t.Errorf("show-toplevel = %q, want the outer repository %q", top, outer)
	}
}

func TestInitWithoutGitInitLeavesDirectoryUntouched(t *testing.T) {
	dir := t.TempDir()

	res, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
	})
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if res.Git != nil {
		t.Fatalf("expected no git result without GitInit, got %+v", res.Git)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		t.Fatal("a repository was created although GitInit was off")
	}
}

func TestInitDryRunOnlyPlansGit(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()

	res, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
		GitInit:      true,
		DryRun:       true,
	})
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if res.Git == nil || res.Git.Initialized {
		t.Fatalf("expected a planned git step, got %+v", res.Git)
	}
	if !strings.Contains(res.Git.Skipped, "dry-run") {
		t.Errorf("skipped reason = %q, want the dry-run plan", res.Git.Skipped)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		t.Fatal("dry-run must not create a repository")
	}
}

func TestInitSetsHooksPathWhenGitHooksAttached(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Modules:      []string{"git-hooks"},
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
		GitInit:      true,
	}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if got := strings.TrimSpace(gitOut(t, dir, "config", "--get", "core.hooksPath")); got != ".githooks" {
		t.Errorf("core.hooksPath = %q, want .githooks", got)
	}
}

func TestInitGitCommitUsesFallbackIdentity(t *testing.T) {
	requireGit(t)
	forceIdentityMissing(t)
	dir := t.TempDir()

	res, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
		GitInit:      true,
	})
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if res.Git == nil || res.Git.Commit == "" {
		t.Fatalf("expected an initial commit even without a configured identity, got %+v", res.Git)
	}
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "fallback identity") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a fallback-identity warning, got %v", res.Warnings)
	}
	if author := strings.TrimSpace(gitOut(t, dir, "log", "-1", "--format=%an <%ae>")); author != "qakit <qakit@localhost>" {
		t.Errorf("author = %q, want the fallback identity", author)
	}
}

func TestInitGitSkipsIgnoredFilesInInitialCommit(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	// A .gitignore shipped with the target repository wins: an ignored file is
	// never force-added, because it may hold local secrets (a real .env).
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("AGENTS.md\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}

	res, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
		GitInit:      true,
	})
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if res.Git == nil || !res.Git.Initialized {
		t.Fatalf("expected an initialized repository, got %+v", res.Git)
	}
	tracked := gitOut(t, dir, "ls-tree", "-r", "--name-only", "HEAD")
	if strings.Contains(tracked, "AGENTS.md") {
		t.Errorf("ignored AGENTS.md was committed:\n%s", tracked)
	}
	if !strings.Contains(tracked, ".qakit.json") {
		t.Errorf("expected .qakit.json in the initial commit:\n%s", tracked)
	}
}

// Regression: `qakit init --no-git` followed by `qakit init` (no --force) must
// not create a repository whose initial commit holds only .qakit.json while
// every other qakit file stays untracked. With nothing written, the git step
// has to skip instead.
func TestReInitWithoutNewFilesSkipsGitRepo(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()

	first, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
		GitInit:      false,
	})
	if err != nil {
		t.Fatalf("first init: %v", err)
	}
	if len(first.Files) == 0 {
		t.Fatal("first init wrote no files; test setup is wrong")
	}

	second, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
		GitInit:      true,
	})
	if err != nil {
		t.Fatalf("second init: %v", err)
	}
	if second.Git == nil {
		t.Fatal("expected a git result, got nil")
	}
	if second.Git.Initialized {
		t.Fatalf("expected the git step to skip when no files were written, got %+v", second.Git)
	}
	if !strings.Contains(second.Git.Skipped, "no files were written") {
		t.Errorf("Skipped = %q, want it to mention no files were written", second.Git.Skipped)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Errorf("no .git directory should exist after a skipped git step, stat err = %v", err)
	}
}

// Regression: when init reports conflicts (exit code 3), the git step must not
// run — no repository and no partial commit may be created.
func TestInitWithConflictsSkipsGitRepo(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()

	first, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
		GitInit:      false,
	})
	if err != nil {
		t.Fatalf("first init: %v", err)
	}
	var managed string
	for _, f := range first.Files {
		if f.Action == engine.ActionCreate {
			managed = f.Path
			break
		}
	}
	if managed == "" {
		t.Fatal("no created managed file found; test setup is wrong")
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(managed)), []byte("local edit\n"), 0o644); err != nil {
		t.Fatalf("overwrite managed file: %v", err)
	}

	second, err := engine.Init(engine.InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "1.0.0",
		GitInit:      true,
	})
	if err != nil {
		t.Fatalf("second init: %v", err)
	}
	if second.Conflicts == 0 {
		t.Fatal("expected conflicts on the second init; test setup is wrong")
	}
	if second.Git == nil {
		t.Fatal("expected a git result, got nil")
	}
	if second.Git.Initialized {
		t.Fatalf("expected the git step to skip on conflicts, got %+v", second.Git)
	}
	if !strings.Contains(second.Git.Skipped, "conflict") {
		t.Errorf("Skipped = %q, want it to mention conflicts", second.Git.Skipped)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Errorf("no .git directory should exist when conflicts were reported, stat err = %v", err)
	}
}
