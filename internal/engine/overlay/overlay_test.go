package overlay

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/lockfile"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// initGitOverlayRepo creates a local git repository with one commit holding
// the given slash-separated files and returns its path plus its file:// URL.
func initGitOverlayRepo(t *testing.T, files map[string]string) (repoDir, repoURL string) {
	t.Helper()
	repoDir = t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repoDir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=qakit-test", "GIT_AUTHOR_EMAIL=qakit-test@example.com",
			"GIT_COMMITTER_NAME=qakit-test", "GIT_COMMITTER_EMAIL=qakit-test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main", ".")
	for rel, content := range files {
		p := filepath.Join(repoDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	run("add", ".")
	run("commit", "-qm", "overlay")
	return repoDir, "file:///" + filepath.ToSlash(repoDir)
}

func countOverlayTempDirs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	n := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "qakit-overlay-") {
			n++
		}
	}
	return n
}

func useTempOverlayCache(t *testing.T) {
	t.Helper()
	t.Cleanup(SetCacheBaseForTest(t.TempDir()))
}

// usePrivateTempDir points os.TempDir() at a test-private directory so parallel
// package test binaries (e.g. internal/engine and internal/engine/overlay)
// cannot leak qakit-overlay-* temp dirs into countOverlayTempDirs.
func usePrivateTempDir(t *testing.T) {
	t.Helper()
	privateTemp := t.TempDir()
	t.Setenv("TMP", privateTemp)
	t.Setenv("TEMP", privateTemp)
	t.Setenv("TMPDIR", privateTemp)
}

func TestResolveOverlayDirClonesGitRepo(t *testing.T) {
	useTempOverlayCache(t)
	usePrivateTempDir(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: From git.\n---\n\n# Git skill\n",
	})

	before := countOverlayTempDirs(t)
	dir, cleanup, err := ResolveDir(t.TempDir(), repoURL)
	if err != nil {
		t.Fatalf("ResolveDir git clone failed: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "skills", "team-git", "SKILL.md"))
	if err != nil {
		t.Fatalf("expected cloned skill in %s: %v", dir, err)
	}
	if !strings.Contains(string(data), "Git skill") {
		t.Fatalf("unexpected cloned content: %q", string(data))
	}

	// The clone is cached persistently (offline reuse); after cleanup no temp
	// dirs are left. (cleanup must run BEFORE counting: on Windows the atomic
	// rename can fall back to a temp dir that only cleanup removes.)
	cleanup()
	if got := countOverlayTempDirs(t); got != before {
		t.Fatalf("leftover overlay temp dirs: before=%d after=%d", before, got)
	}
}

func TestResolveOverlayDirClonesGitBranch(t *testing.T) {
	useTempOverlayCache(t)
	repoDir, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: main branch.\n---\n\n# Main content\n",
	})

	// Add a second branch whose skill content differs.
	cmd := exec.Command("git", "checkout", "-qb", "team")
	cmd.Dir = repoDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git checkout -b team: %v\n%s", err, out)
	}
	skillPath := filepath.Join(repoDir, "skills", "team-git", "SKILL.md")
	if err := os.WriteFile(skillPath, []byte("---\nname: team-git\ndescription: team branch.\n---\n\n# Team branch content\n"), 0o644); err != nil {
		t.Fatalf("write branch skill: %v", err)
	}
	for _, args := range [][]string{
		{"add", "."},
		{"-c", "user.email=qakit-test@example.com", "-c", "user.name=qakit-test", "commit", "-qm", "team branch"},
	} {
		c := exec.Command("git", args...)
		c.Dir = repoDir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	dir, cleanup, err := ResolveDir(t.TempDir(), repoURL+"#team")
	if err != nil {
		t.Fatalf("ResolveDir with #team failed: %v", err)
	}
	defer cleanup()

	data, err := os.ReadFile(filepath.Join(dir, "skills", "team-git", "SKILL.md"))
	if err != nil {
		t.Fatalf("read cloned branch skill: %v", err)
	}
	if !strings.Contains(string(data), "Team branch content") {
		t.Fatalf("expected #team branch content, got %q", string(data))
	}
}

func TestResolveOverlayDirGitCloneErrorCleansUp(t *testing.T) {
	usePrivateTempDir(t)
	before := countOverlayTempDirs(t)
	_, _, err := ResolveDir(t.TempDir(), "file:///nonexistent/qakit-overlay-does-not-exist.git")
	if err == nil || !strings.Contains(err.Error(), "clone overlay") {
		t.Fatalf("expected clone error, got %v", err)
	}
	if got := countOverlayTempDirs(t); got != before {
		t.Fatalf("failed clone left temp dirs behind: before=%d after=%d", before, got)
	}
}

func TestResolveOverlayDirGitCloneTimeout(t *testing.T) {
	usePrivateTempDir(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{"README.md": "# overlay\n"})

	before := countOverlayTempDirs(t)
	start := time.Now()
	// Deadline already expired before git starts: the clone must fail fast
	// instead of running to the default 60s.
	_, _, err := ResolveDirWithTimeout(t.TempDir(), repoURL, time.Nanosecond)
	if err == nil {
		t.Fatalf("expected timeout error from expired clone deadline")
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("clone was not bounded by the timeout, took %s", elapsed)
	}
	if got := countOverlayTempDirs(t); got != before {
		t.Fatalf("timed-out clone left temp dirs behind: before=%d after=%d", before, got)
	}
}

func TestIsGitOverlaySource(t *testing.T) {
	for _, src := range []string{
		"https://github.com/acme/qa-overlay.git",
		"https://github.com/acme/qa-overlay.git#main",
		"git@github.com:acme/qa-overlay.git",
		"ssh://git@example.com/team/overlay.git",
		"file:///tmp/overlay.git",
		"./local-repo.git",
	} {
		if !isGitOverlaySource(src) {
			t.Errorf("expected %q to be detected as git overlay source", src)
		}
	}
	for _, src := range []string{"./team-overlay", "../shared/qa", `C:\team\overlay`} {
		if isGitOverlaySource(src) {
			t.Errorf("expected %q to be detected as local dir overlay", src)
		}
	}
}

// An overlay source like "--upload-pack=<cmd>.git" must be rejected before git
// is ever invoked: without the guard, git parses it as an option and executes
// the command during clone.
func TestResolveOverlayDirRejectsOptionInjection(t *testing.T) {
	for _, src := range []string{
		"--upload-pack=touch /tmp/qakit-pwned.git",
		"-oProxyCommand=evil.git",
		"https://example.com/overlay.git#--upload-pack=evil",
	} {
		_, _, err := ResolveDir(t.TempDir(), src)
		if err == nil {
			t.Errorf("expected error for overlay source %q, got nil", src)
			continue
		}
		if !strings.Contains(err.Error(), "must not start with '-'") {
			t.Errorf("unexpected error for %q: %v", src, err)
		}
	}
	if _, err := os.Stat("/tmp/qakit-pwned.git"); !os.IsNotExist(err) {
		t.Fatalf("option injection executed: /tmp/qakit-pwned.git exists")
	}
}

// A remote overlay must be cloned once into the persistent cache and then
// reused — with the pinned commit from .qakit.json — without further clones,
// so `qakit status` and the pre-commit hook work offline.
func TestResolveOverlayDirCachesAndPinsCommit(t *testing.T) {
	useTempOverlayCache(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: From git.\n---\n\n# Git skill\n",
	})

	dir1, commit, cleanup1, err := ResolveDirPinned(t.TempDir(), repoURL, "", false, DefaultGitTimeout, nil)
	if err != nil {
		t.Fatalf("first resolve failed: %v", err)
	}
	defer cleanup1()
	if commit == "" {
		t.Fatalf("expected resolved commit SHA, got empty")
	}

	// Second call with the pinned commit must reuse the cache (same dir, no clone).
	dir2, commit2, cleanup2, err := ResolveDirPinned(t.TempDir(), repoURL, commit, false, DefaultGitTimeout, nil)
	if err != nil {
		t.Fatalf("pinned resolve failed: %v", err)
	}
	defer cleanup2()
	if dir1 != dir2 || commit2 != commit {
		t.Fatalf("expected cache reuse: dir %q/%q commit %q/%q", dir1, dir2, commit, commit2)
	}

	// A pin that cannot be resolved must be an error, never a silent upgrade
	// to the branch HEAD (that is what used to move the lockfile on plain sync).
	_, _, cleanup3, err := ResolveDirPinned(t.TempDir(), repoURL, "0000000000000000000000000000000000000000", false, DefaultGitTimeout, nil)
	if err == nil {
		t.Fatalf("expected an error for an unreachable pinned commit, got nil")
	}
	if !strings.Contains(err.Error(), "pinned commit") {
		t.Fatalf("expected a pinned-commit error, got: %v", err)
	}
	cleanup3()
}

// On a cache miss the pinned SHA must be fetched and checked out even when the
// branch HEAD has moved on — a plain sync/status must not move the pin.
func TestResolveOverlayDirPinnedFetchesPinnedCommitNotHEAD(t *testing.T) {
	useTempOverlayCache(t)
	repoDir, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: v1.\n---\n\n# v1\n",
	})
	gitRevParse := func(rev string) string {
		t.Helper()
		cmd := exec.Command("git", "-C", repoDir, "rev-parse", rev)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git rev-parse %s: %v", rev, err)
		}
		return strings.TrimSpace(string(out))
	}
	first := gitRevParse("HEAD")
	// Allow fetching arbitrary SHAs over file:// in the test remote.
	cfg := exec.Command("git", "-C", repoDir, "config", "uploadpack.allowAnySHA1InWant", "true")
	if out, err := cfg.CombinedOutput(); err != nil {
		t.Fatalf("git config: %v\n%s", err, out)
	}
	// Move the branch HEAD forward.
	if err := os.WriteFile(filepath.Join(repoDir, "skills/team-git/SKILL.md"), []byte("---\nname: team-git\ndescription: v2.\n---\n\n# v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-qm", "v2"}} {
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	dir, commit, cleanup, err := ResolveDirPinned(t.TempDir(), repoURL, first, false, DefaultGitTimeout, nil)
	if err != nil {
		t.Fatalf("pinned resolve failed: %v", err)
	}
	defer cleanup()
	if commit != first {
		t.Fatalf("expected pinned commit %s, got %s (HEAD moved and leaked through)", first, commit)
	}
	content, err := os.ReadFile(filepath.Join(dir, "skills", "team-git", "SKILL.md"))
	if err != nil {
		t.Fatalf("read pinned skill: %v", err)
	}
	if !strings.Contains(string(content), "v1") {
		t.Fatalf("expected content from the pinned commit (v1), got:\n%s", content)
	}
}

// The cache root may not exist on a fresh machine: resolving must create the
// parent directories instead of silently falling back to a temp clone on
// every command.
func TestResolveOverlayDirCreatesCacheParentDir(t *testing.T) {
	t.Cleanup(SetCacheBaseForTest(filepath.Join(t.TempDir(), "does", "not", "exist")))

	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: From git.\n---\n\n# Git skill\n",
	})
	_, commit, cleanup, err := ResolveDirPinned(t.TempDir(), repoURL, "", false, DefaultGitTimeout, nil)
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	defer cleanup()

	cacheDir := CacheDir(repoURL, commit)
	info, err := os.Stat(cacheDir)
	if err != nil || !info.IsDir() {
		t.Fatalf("expected cache dir %s to be created, stat err: %v", cacheDir, err)
	}
	marker, err := os.ReadFile(filepath.Join(cacheDir, CacheMarker))
	if err != nil {
		t.Fatalf("cache marker missing: %v", err)
	}
	if !strings.Contains(string(marker), commit) {
		t.Fatalf("cache marker does not record the commit: %q", marker)
	}
}

// A tampered .qakit.json must never reach git as an option: overlay_commit
// "--upload-pack=<cmd>" has to be rejected before any git invocation.
func TestPinnedOverlayCommitRejectsOptionInjection(t *testing.T) {
	dir := t.TempDir()
	m := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.6.2",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Overlay:       "file:///tmp/overlay.git",
		OverlayCommit: "--upload-pack=touch /tmp/qakit-pwned",
		Files:         map[string]manifest.FileEntry{},
	}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	if got, err := PinnedCommit(dir, &m); err != nil || got != "" {
		t.Fatalf("invalid overlay_commit must yield no pin and no error, got %q, %v", got, err)
	}
}

// A lockfile that exists but is broken (invalid SHA) must surface an error —
// silently skipping it would use the latest overlay version without a trace.
func TestPinnedOverlayCommitBrokenLockfileIsAnError(t *testing.T) {
	dir := t.TempDir()
	m := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.6.2",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Overlay:       "file:///tmp/overlay.git",
		Files:         map[string]manifest.FileEntry{},
	}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	if err := os.WriteFile(lockfile.Path(dir), []byte(`{"schemaVersion":1,"overlay":{"source":"file:///tmp/overlay.git","commit":"not-a-sha"}}`), 0o644); err != nil {
		t.Fatalf("write broken lockfile: %v", err)
	}
	if _, err := PinnedCommit(dir, &m); err == nil {
		t.Fatalf("expected an error for a broken lockfile, got nil")
	}
}

// The pin handed to ResolveDirPinned is validated as a commit SHA and
// passed after "--": a malicious value errors out instead of executing.
func TestResolveOverlayDirPinnedRejectsInvalidPin(t *testing.T) {
	useTempOverlayCache(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: From git.\n---\n\n# Git skill\n",
	})
	pwned := filepath.Join(t.TempDir(), "pwned")
	_, _, cleanup, err := ResolveDirPinned(t.TempDir(), repoURL, "--upload-pack=touch "+pwned, false, DefaultGitTimeout, nil)
	if err == nil || !strings.Contains(err.Error(), "not a valid commit SHA") {
		t.Fatalf("expected a valid-commit error, got: %v", err)
	}
	cleanup()
	if _, statErr := os.Stat(pwned); !os.IsNotExist(statErr) {
		t.Fatalf("command from the pin was executed (marker file exists)")
	}
}

func TestRemoteHeadAnnotatedTagReturnsPeeledCommit(t *testing.T) {
	repoDir, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-tag/SKILL.md": "---\nname: team-tag\ndescription: Tagged.\n---\n\n# Tag\n",
	})
	headOut, err := exec.Command("git", "-C", repoDir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v", err)
	}
	wantCommit := strings.TrimSpace(string(headOut))

	tagCmd := exec.Command("git", "-C", repoDir, "tag", "-a", "v1.0.0", "-m", "annotated release")
	tagCmd.Env = append(os.Environ(), "GIT_COMMITTER_NAME=qakit-test", "GIT_COMMITTER_EMAIL=qakit-test@example.com")
	if out, err := tagCmd.CombinedOutput(); err != nil {
		t.Fatalf("git tag -a: %v\n%s", err, out)
	}

	got, err := RemoteHead(repoURL+"#v1.0.0", DefaultGitTimeout)
	if err != nil {
		t.Fatalf("RemoteHead annotated tag: %v", err)
	}
	if got != wantCommit {
		t.Fatalf("RemoteHead annotated tag returned %q, want peeled commit %q", got, wantCommit)
	}
}

func TestIsCachedWriteLockAndPruneCache(t *testing.T) {
	useTempOverlayCache(t)
	repoDir, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-prune/SKILL.md": "---\nname: team-prune\ndescription: v1.\n---\n\n# v1\n",
	})

	_, commit1, cleanup1, err := ResolveDirPinned(t.TempDir(), repoURL, "", false, DefaultGitTimeout, nil)
	if err != nil {
		t.Fatalf("resolve v1: %v", err)
	}
	cleanup1()
	if !IsCached(repoURL, commit1) {
		t.Fatalf("expected commit1 %s to be cached", commit1)
	}

	// Write lockfile and verify PinnedCommit reads it back.
	targetDir := t.TempDir()
	if err := WriteLock(targetDir, repoURL, commit1); err != nil {
		t.Fatalf("WriteLock: %v", err)
	}
	m := manifest.Manifest{Overlay: repoURL}
	if got, err := PinnedCommit(targetDir, &m); err != nil || got != commit1 {
		t.Fatalf("PinnedCommit = (%q, %v), want (%q, nil)", got, err, commit1)
	}

	// Advance repo and cache commit2, then prune commit1.
	if err := os.WriteFile(filepath.Join(repoDir, "skills/team-prune/SKILL.md"),
		[]byte("---\nname: team-prune\ndescription: v2.\n---\n\n# v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-qm", "v2"}} {
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	_, commit2, cleanup2, err := ResolveDirPinned(t.TempDir(), repoURL, "", true, DefaultGitTimeout, nil)
	if err != nil {
		t.Fatalf("resolve v2: %v", err)
	}
	cleanup2()
	if !IsCached(repoURL, commit2) {
		t.Fatalf("expected commit2 %s to be cached", commit2)
	}

	PruneCache(repoURL, commit2)
	if IsCached(repoURL, commit1) {
		t.Fatalf("expected stale commit1 %s to be pruned", commit1)
	}
	if !IsCached(repoURL, commit2) {
		t.Fatalf("expected active commit2 %s to remain cached", commit2)
	}
}

func TestIsRemoteSource(t *testing.T) {
	remote := []string{
		"https://github.com/acme/qa-overlay.git",
		"https://github.com/acme/qa-overlay.git#main",
		"http://example.com/overlay.git",
		"git@github.com:acme/qa-overlay.git",
		"ssh://git@example.com/team/overlay.git",
		"file:///tmp/overlay.git",
		"  https://github.com/acme/qa-overlay.git  ",
		"repo.git",
	}
	for _, src := range remote {
		if !IsRemoteSource(src) {
			t.Errorf("IsRemoteSource(%q) = false, want true", src)
		}
	}
	local := []string{
		"",
		"./team-overlay",
		"../shared/qa",
		`C:\team\overlay`,
		"/abs/path/overlay",
		"team-overlay",
	}
	for _, src := range local {
		if IsRemoteSource(src) {
			t.Errorf("IsRemoteSource(%q) = true, want false", src)
		}
	}
}

func TestWriteLockEdgeCases(t *testing.T) {
	// Empty overlay removes the lockfile.
	dir := t.TempDir()
	if err := WriteLock(dir, "", "abc123"); err != nil {
		t.Fatalf("WriteLock empty overlay: %v", err)
	}
	if _, err := os.Stat(lockfile.Path(dir)); !os.IsNotExist(err) {
		t.Fatalf("expected no lockfile after WriteLock with empty overlay")
	}

	// Empty commit removes the lockfile.
	if err := WriteLock(dir, "https://github.com/acme/qa.git", ""); err != nil {
		t.Fatalf("WriteLock empty commit: %v", err)
	}
	if _, err := os.Stat(lockfile.Path(dir)); !os.IsNotExist(err) {
		t.Fatalf("expected no lockfile after WriteLock with empty commit")
	}

	// Local (non-git) overlay removes the lockfile.
	if err := WriteLock(dir, "./local-overlay", "abc123"); err != nil {
		t.Fatalf("WriteLock local overlay: %v", err)
	}
	if _, err := os.Stat(lockfile.Path(dir)); !os.IsNotExist(err) {
		t.Fatalf("expected no lockfile after WriteLock with local overlay")
	}

	// Valid git overlay writes the lockfile.
	src := "https://github.com/acme/qa.git"
	commit := "abcdef1234567890abcdef1234567890abcdef12"
	if err := WriteLock(dir, src, commit); err != nil {
		t.Fatalf("WriteLock git overlay: %v", err)
	}
	lf, err := lockfile.Load(dir)
	if err != nil {
		t.Fatalf("lockfile.Load: %v", err)
	}
	if lf.Overlay == nil || lf.Overlay.Source != src || lf.Commit() != commit {
		t.Fatalf("unexpected lockfile content: %+v", lf.Overlay)
	}

	// Rewriting with the same source+commit preserves resolvedAt.
	firstResolvedAt := lf.Overlay.ResolvedAt
	if firstResolvedAt == "" {
		t.Fatalf("expected non-empty resolvedAt")
	}
	if err := WriteLock(dir, src, commit); err != nil {
		t.Fatalf("WriteLock rewrite: %v", err)
	}
	lf2, err := lockfile.Load(dir)
	if err != nil {
		t.Fatalf("lockfile.Load after rewrite: %v", err)
	}
	if lf2.Overlay.ResolvedAt != firstResolvedAt {
		t.Fatalf("resolvedAt changed on rewrite: %q -> %q", firstResolvedAt, lf2.Overlay.ResolvedAt)
	}

	// Writing a different commit updates resolvedAt.
	commit2 := "1111111111111111111111111111111111111111"
	if err := WriteLock(dir, src, commit2); err != nil {
		t.Fatalf("WriteLock new commit: %v", err)
	}
	lf3, err := lockfile.Load(dir)
	if err != nil {
		t.Fatalf("lockfile.Load after commit change: %v", err)
	}
	if lf3.Commit() != commit2 {
		t.Fatalf("expected commit %q, got %q", commit2, lf3.Commit())
	}

	// Removing via empty overlay deletes an existing lockfile.
	if err := WriteLock(dir, "", ""); err != nil {
		t.Fatalf("WriteLock remove: %v", err)
	}
	if _, err := os.Stat(lockfile.Path(dir)); !os.IsNotExist(err) {
		t.Fatalf("expected lockfile to be removed")
	}
}

func TestResolveDirPinnedSupportsCommitSHARef(t *testing.T) {
	useTempOverlayCache(t)
	repoDir, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/v1/SKILL.md": "---\nname: v1\ndescription: Version 1.\n---\n\n# V1\n",
	})
	firstSHA := gitHead(repoDir)

	// Add a second commit so HEAD moves past firstSHA.
	v2Path := filepath.Join(repoDir, "skills", "v2", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(v2Path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v2Path, []byte("---\nname: v2\ndescription: Version 2.\n---\n\n# V2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-C", repoDir, "add", "."},
		{"-C", repoDir, "-c", "user.name=qakit-test", "-c", "user.email=qakit-test@example.com", "commit", "-q", "-m", "v2"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	pinnedSource := repoURL + "#" + firstSHA
	dir, commit, cleanup, err := ResolveDirPinned(t.TempDir(), pinnedSource, "", false, DefaultGitTimeout, nil)
	if err != nil {
		t.Fatalf("ResolveDirPinned with #<sha>: %v", err)
	}
	defer cleanup()
	if commit != firstSHA {
		t.Fatalf("resolved commit = %q, want %q", commit, firstSHA)
	}
	if _, err := os.Stat(filepath.Join(dir, "skills", "v2", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("checked out HEAD instead of pinned commit SHA")
	}

	remote, err := RemoteHead(pinnedSource, DefaultGitTimeout)
	if err != nil || remote != firstSHA {
		t.Fatalf("RemoteHead(%q) = %q, %v; want %q", pinnedSource, remote, err, firstSHA)
	}
}

func TestResolveDirPinnedWithPolicyEnforcesSignedWithoutManifest(t *testing.T) {
	useTempOverlayCache(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/unsigned/SKILL.md": "---\nname: unsigned\ndescription: Unsigned.\n---\n\n# Unsigned\n",
	})
	_, _, cleanup, err := ResolveDirPinnedWithPolicy(t.TempDir(), repoURL, "", false, true, DefaultGitTimeout, nil)
	defer cleanup()
	if err == nil || !strings.Contains(err.Error(), "no valid trusted signature") {
		t.Fatalf("expected signature verification failure on unsigned commit, got: %v", err)
	}
}
