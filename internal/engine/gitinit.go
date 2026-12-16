package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// GitInitResult reports what the post-init Git step did, or would do on a
// dry run. The outcome is data, so --json consumers can tell an initialized
// repository from a skipped one without parsing warnings.
type GitInitResult struct {
	Initialized bool   `json:"initialized,omitempty"`
	Branch      string `json:"branch,omitempty"`
	Commit      string `json:"commit,omitempty"`
	Files       int    `json:"files,omitempty"`
	Skipped     string `json:"skipped,omitempty"`
}

const (
	gitDefaultBranch        = "main"
	gitInitialCommitMessage = "chore: initialize qakit QA skills"
	// The fallback identity is used only when this machine has no user.name /
	// user.email (common on CI): a repository with history is what --changed,
	// --since, `watch`, and the committed-gate checks need, and the fallback is
	// reported as a warning rather than applied silently.
	gitFallbackName  = "qakit"
	gitFallbackEmail = "qakit@localhost"
)

// initGitRepo creates a Git repository in dir with one initial commit holding
// the files this init wrote. It deliberately does nothing when dir already
// lives in a work tree: a nested repository would shadow the parent one and
// make `git rev-parse --show-prefix` report "" inside a monorepo. A missing
// git binary is not an error either, because qakit never requires Git.
// Failures are returned as warnings; they never fail the init itself.
func initGitRepo(dir string, created, modules []string, dryRun bool) (*GitInitResult, []string) {
	if _, err := exec.LookPath("git"); err != nil {
		return &GitInitResult{Skipped: "git is not installed; skipped creating a Git repository"}, nil
	}
	if gitInWorkTree(dir) {
		return &GitInitResult{Skipped: "already inside a Git work tree; nested repositories are never created"}, nil
	}
	if len(created) == 0 {
		return &GitInitResult{Skipped: "no files were written; nothing to commit"}, nil
	}
	if dryRun {
		return &GitInitResult{Skipped: fmt.Sprintf("dry-run: would run git init -b %s and commit %d file(s)", gitDefaultBranch, len(created))}, nil
	}

	var warnings []string
	branch := gitDefaultBranch
	if _, err := gitRun(dir, "init", "-b", gitDefaultBranch); err != nil {
		// Git older than 2.28 has no `init -b`: fall back to the configured
		// default branch instead of failing the init.
		if _, ferr := gitRun(dir, "init"); ferr != nil {
			return &GitInitResult{Skipped: "git init failed: " + ferr.Error()}, nil
		}
		warnings = append(warnings, fmt.Sprintf("git init -b %s is unsupported by this git; the repository was created on your configured default branch", gitDefaultBranch))
		if out, herr := gitRun(dir, "symbolic-ref", "--short", "HEAD"); herr == nil {
			if b := strings.TrimSpace(out); b != "" {
				branch = b
			}
		}
	}

	res := &GitInitResult{Initialized: true, Branch: branch}
	staged, warn := stageableFiles(dir, created)
	if warn != "" {
		warnings = append(warnings, warn)
	}
	if len(staged) > 0 {
		if _, err := gitRun(dir, append([]string{"add", "--"}, staged...)...); err != nil {
			warnings = append(warnings, err.Error())
			staged = nil
		}
	}
	if len(staged) == 0 {
		res.Skipped = "repository created, but no file could be staged; there is no initial commit yet"
		return res, warnings
	}

	commitArgs := []string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=", "commit", "-q", "-m", gitInitialCommitMessage}
	if _, err := gitRun(dir, commitArgs...); err != nil {
		fallback := append([]string{"-c", "user.name=" + gitFallbackName, "-c", "user.email=" + gitFallbackEmail}, commitArgs...)
		if _, ferr := gitRun(dir, fallback...); ferr != nil {
			res.Skipped = "repository created, but the initial commit failed: " + ferr.Error()
			return res, warnings
		}
		warnings = append(warnings, fmt.Sprintf("no git user.name/user.email configured; the initial commit uses the fallback identity %s <%s>", gitFallbackName, gitFallbackEmail))
	}
	res.Files = len(staged)
	if out, err := gitRun(dir, "rev-parse", "--short", "HEAD"); err == nil {
		res.Commit = strings.TrimSpace(out)
	}

	// The git-hooks module drives hooks through core.hooksPath, so a repository
	// created after attaching it must point there as well (the same value
	// `qakit doctor --fix` sets). The initial commit above runs with an empty
	// hooksPath so qakit's own hooks never gate it.
	if containsString(modules, "git-hooks") {
		if _, err := gitRun(dir, "config", "core.hooksPath", ".githooks"); err != nil {
			warnings = append(warnings, err.Error())
		}
	}
	return res, warnings
}

// gitInWorkTree reports whether dir already sits inside a Git work tree. A
// missing git binary and a directory outside any repository both look like
// "not a repository" here, which is exactly the answer the caller needs.
func gitInWorkTree(dir string) bool {
	out, err := gitRun(dir, "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(out) == "true"
}

// gitRun runs one git command in dir and returns its stdout. The error carries
// git's first stderr line, so a warning quotes git instead of a bare exit
// status.
func gitRun(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", gitSubcommand(args), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// gitSubcommand returns the first non-option argument, so warnings name the
// subcommand even when global -c overrides come first.
func gitSubcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-c":
			i++ // skip the option's value
		case strings.HasPrefix(args[i], "-"):
			continue
		default:
			return args[i]
		}
	}
	return "git"
}

// stageableFiles keeps the paths that exist on disk and are not excluded by the
// repository's own ignore rules, so the initial commit holds exactly the files
// qakit just wrote and never forces an ignored file (such as a real .env) in.
// A warning string instead of an error keeps the caller's flow: a repository
// without an initial commit is still better than no repository.
func stageableFiles(dir string, created []string) ([]string, string) {
	existing := make([]string, 0, len(created))
	for _, p := range created {
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p))); err == nil {
			existing = append(existing, p)
		}
	}
	if len(existing) == 0 {
		return nil, ""
	}
	ignored, err := gitIgnoredPaths(dir, existing)
	if err != nil {
		return existing, err.Error()
	}
	kept := make([]string, 0, len(existing))
	for _, p := range existing {
		if !ignored[p] {
			kept = append(kept, p)
		}
	}
	return kept, ""
}

// gitIgnoredPaths returns the subset of paths matched by the ignore rules git
// would apply in dir. `git check-ignore --stdin -z` exits 1 when nothing is
// ignored, which is a normal answer here, not a failure.
func gitIgnoredPaths(dir string, paths []string) (map[string]bool, error) {
	cmd := exec.Command("git", "-C", dir, "check-ignore", "--stdin", "-z")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\x00") + "\x00")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			return nil, fmt.Errorf("git check-ignore: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
		return nil, nil
	}
	ignored := make(map[string]bool, len(paths))
	for _, p := range strings.Split(stdout.String(), "\x00") {
		if p = strings.TrimSpace(p); p != "" {
			ignored[p] = true
		}
	}
	return ignored, nil
}

// createdPaths lists the files the initial commit holds: every file this init
// wrote or overwrote, plus the manifest, which reconcile reports separately
// from the file list. Files skipped as conflicts, left unmanaged, or removed
// are not part of the commit. The manifest joins the commit only when at
// least one file was written — otherwise the commit would hold a lone
// .qakit.json and leave every other qakit file untracked.
func createdPaths(files []FileResult) []string {
	out := make([]string, 0, len(files)+1)
	seen := make(map[string]bool, len(files)+1)
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, f := range files {
		switch f.Action {
		case ActionCreate, ActionOverwrite, ActionUpdate:
			add(f.Path)
		}
	}
	if len(out) > 0 {
		add(manifest.FileName)
	}
	return out
}
