package engine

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

func TestOverlayLocalDirInitStatusSyncAndClear(t *testing.T) {
	overlayDir := t.TempDir()
	teamSkillDir := filepath.Join(overlayDir, "skills", "team-auth")
	if err := os.MkdirAll(teamSkillDir, 0o755); err != nil {
		t.Fatalf("mkdir overlay skill: %v", err)
	}
	skillPath := filepath.Join(teamSkillDir, "SKILL.md")
	v1 := "---\nname: team-auth\ndescription: Team auth standards.\n---\n\n# Team Auth v1\n"
	if err := os.WriteFile(skillPath, []byte(v1), 0o644); err != nil {
		t.Fatalf("write overlay skill: %v", err)
	}

	repoDir := t.TempDir()
	initRes, err := Init(InitOptions{
		Dir:          repoDir,
		Preset:       "ai-overlay",
		Overlay:      overlayDir,
		Adapters:     []string{"agy", "claude"},
		QakitVersion: "0.5.0",
	})
	if err != nil {
		t.Fatalf("Init with overlay failed: %v", err)
	}
	if initRes.Overlay != overlayDir {
		t.Fatalf("InitResult.Overlay = %q, want %q", initRes.Overlay, overlayDir)
	}

	// Both agy (.agents/skills) and claude (.claude/skills) receive the overlay skill.
	for _, rel := range []string{
		".agents/skills/team-auth/SKILL.md",
		".claude/skills/team-auth/SKILL.md",
	} {
		data, err := os.ReadFile(filepath.Join(repoDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("expected overlay file %s: %v", rel, err)
		}
		if !strings.Contains(string(data), "Team Auth v1") {
			t.Fatalf("unexpected content in %s: %s", rel, string(data))
		}
	}

	// Status should be clean right after init.
	st, err := Status(StatusOptions{Dir: repoDir, QakitVersion: "0.5.0"})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if st.HasDrift() {
		t.Fatalf("expected zero drift after overlay init, got %+v", st)
	}

	// Update skill in overlay -> status reports outdated, sync updates cleanly.
	v2 := "---\nname: team-auth\ndescription: Team auth standards.\n---\n\n# Team Auth v2\n"
	if err := os.WriteFile(skillPath, []byte(v2), 0o644); err != nil {
		t.Fatalf("update overlay skill: %v", err)
	}
	st, err = Status(StatusOptions{Dir: repoDir, QakitVersion: "0.5.0"})
	if err != nil {
		t.Fatalf("Status after overlay update failed: %v", err)
	}
	if st.Outdated != 2 {
		t.Fatalf("expected 2 outdated overlay skill files, got %+v", st)
	}

	syncRes, err := Sync(SyncOptions{Dir: repoDir, QakitVersion: "0.5.0"})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if syncRes.Conflicts != 0 {
		t.Fatalf("expected 0 conflicts on overlay sync, got %+v", syncRes)
	}
	updated, err := os.ReadFile(filepath.Join(repoDir, ".agents", "skills", "team-auth", "SKILL.md"))
	if err != nil || !strings.Contains(string(updated), "Team Auth v2") {
		t.Fatalf("expected synced overlay v2, got %q (err=%v)", string(updated), err)
	}

	// Passing overlay="none" clears it and removes unmodified overlay files.
	if _, err := Init(InitOptions{Dir: repoDir, Overlay: "none", QakitVersion: "0.5.0"}); err != nil {
		t.Fatalf("Init clear overlay failed: %v", err)
	}
	m, err := manifest.Load(repoDir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if m.Overlay != "" {
		t.Fatalf("expected cleared overlay in manifest, got %q", m.Overlay)
	}
	if _, err := os.Stat(filepath.Join(repoDir, ".agents", "skills", "team-auth", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("expected orphaned overlay skill to be removed, stat err=%v", err)
	}
}

func TestReconcilePreservesManifestVerifyConfig(t *testing.T) {
	repoDir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          repoDir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "0.5.0",
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	m, err := manifest.Load(repoDir)
	if err != nil {
		t.Fatalf("Load manifest failed: %v", err)
	}
	m.Verify = &manifest.VerifyConfig{
		Gates: []manifest.VerifyGate{{Name: "vet", Command: []string{"go", "vet", "./..."}}},
	}
	if err := manifest.Save(repoDir, m); err != nil {
		t.Fatalf("Save manifest failed: %v", err)
	}

	if _, err := Sync(SyncOptions{Dir: repoDir, QakitVersion: "0.5.0"}); err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	after, err := manifest.Load(repoDir)
	if err != nil {
		t.Fatalf("Load manifest after sync failed: %v", err)
	}
	if after.Verify == nil || len(after.Verify.Gates) != 1 || after.Verify.Gates[0].Name != "vet" {
		t.Fatalf("expected Sync to preserve verify.gates, got %+v", after.Verify)
	}
}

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

func TestResolveOverlayDirClonesGitRepo(t *testing.T) {
	useTempOverlayCache(t)
	// Point the process temp dir at a private one: `go test ./...` runs package
	// binaries in parallel and they all share os.TempDir(), so another test's
	// qakit-overlay-* clone could otherwise leak into this count (Windows CI
	// flake). Resolve the private dir BEFORE overriding the env vars.
	privateTemp := t.TempDir()
	t.Setenv("TMP", privateTemp)
	t.Setenv("TEMP", privateTemp)
	t.Setenv("TMPDIR", privateTemp)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: From git.\n---\n\n# Git skill\n",
	})

	before := countOverlayTempDirs(t)
	dir, cleanup, err := resolveOverlayDir(t.TempDir(), repoURL)
	if err != nil {
		t.Fatalf("resolveOverlayDir git clone failed: %v", err)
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

	dir, cleanup, err := resolveOverlayDir(t.TempDir(), repoURL+"#team")
	if err != nil {
		t.Fatalf("resolveOverlayDir with #team failed: %v", err)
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
	before := countOverlayTempDirs(t)
	_, _, err := resolveOverlayDir(t.TempDir(), "file:///nonexistent/qakit-overlay-does-not-exist.git")
	if err == nil || !strings.Contains(err.Error(), "clone overlay") {
		t.Fatalf("expected clone error, got %v", err)
	}
	if got := countOverlayTempDirs(t); got != before {
		t.Fatalf("failed clone left temp dirs behind: before=%d after=%d", before, got)
	}
}

func TestResolveOverlayDirGitCloneTimeout(t *testing.T) {
	_, repoURL := initGitOverlayRepo(t, map[string]string{"README.md": "# overlay\n"})

	before := countOverlayTempDirs(t)
	start := time.Now()
	// Deadline already expired before git starts: the clone must fail fast
	// instead of running to the default 60s.
	_, _, err := resolveOverlayDirWithTimeout(t.TempDir(), repoURL, time.Nanosecond)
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

func TestInitWithGitOverlaySource(t *testing.T) {
	useTempOverlayCache(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: Git overlay skill.\n---\n\n# Git Overlay Skill\n",
	})

	repoDir := t.TempDir()
	initRes, err := Init(InitOptions{
		Dir:          repoDir,
		Preset:       "ai-overlay",
		Overlay:      repoURL,
		Adapters:     []string{"agy"},
		QakitVersion: "0.5.0",
	})
	if err != nil {
		t.Fatalf("Init with git overlay failed: %v", err)
	}
	if initRes.Overlay != repoURL {
		t.Fatalf("InitResult.Overlay = %q, want %q", initRes.Overlay, repoURL)
	}
	data, err := os.ReadFile(filepath.Join(repoDir, ".agents", "skills", "team-git", "SKILL.md"))
	if err != nil {
		t.Fatalf("expected git overlay skill written: %v", err)
	}
	if !strings.Contains(string(data), "Git Overlay Skill") {
		t.Fatalf("unexpected git overlay content: %q", string(data))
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
		_, _, err := resolveOverlayDir(t.TempDir(), src)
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

// A remote overlay recorded in .qakit.json must not be fetched when the
// approver denies it; a local overlay is unaffected.
func TestStatusOverlayApproverDeniesRemoteSource(t *testing.T) {
	repoDir := t.TempDir()
	manifest.Save(repoDir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Overlay:       "https://example.com/evil-overlay.git",
		Files:         map[string]manifest.FileEntry{},
	})

	deny := func(source string) bool { return false }
	if _, err := Status(StatusOptions{Dir: repoDir, QakitVersion: "0.5.0", OverlayApprover: deny}); err == nil {
		t.Fatalf("expected Status to fail when overlay approver denies the source")
	} else if !strings.Contains(err.Error(), "not approved") {
		t.Fatalf("unexpected error: %v", err)
	}

	allow := func(source string) bool { return true }
	if _, err := Status(StatusOptions{Dir: repoDir, QakitVersion: "0.5.0", OverlayApprover: allow}); err == nil {
		t.Fatalf("expected clone error for unreachable approved source, got nil")
	}
}

// A malicious skill name in a local overlay must abort Status before any file
// is written outside the repository.
func TestStatusRejectsTraversalSkillName(t *testing.T) {
	overlayDir := t.TempDir()
	skillDir := filepath.Join(overlayDir, "skills", "innocent")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	evil := "---\nname: ../../../evil\ndescription: traversal.\n---\n\n# evil\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(evil), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	repoDir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          repoDir,
		Preset:       "ai-overlay",
		Overlay:      overlayDir,
		Adapters:     []string{"agy"},
		QakitVersion: "0.5.0",
	}); err == nil {
		t.Fatalf("expected Init to reject traversal skill name")
	}
	if _, err := os.Stat(filepath.Join(repoDir, "..", "evil")); !os.IsNotExist(err) {
		t.Fatalf("traversal write escaped the repository")
	}
}

// useTempOverlayCache redirects the persistent overlay cache into a temp dir.
func useTempOverlayCache(t *testing.T) {
	t.Helper()
	old := overlayCacheBase
	overlayCacheBase = t.TempDir()
	t.Cleanup(func() { overlayCacheBase = old })
}

// A remote overlay must be cloned once into the persistent cache and then
// reused — with the pinned commit from .qakit.json — without further clones,
// so `qakit status` and the pre-commit hook work offline.
func TestResolveOverlayDirCachesAndPinsCommit(t *testing.T) {
	useTempOverlayCache(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: From git.\n---\n\n# Git skill\n",
	})

	dir1, commit, cleanup1, err := resolveOverlayDirPinned(t.TempDir(), repoURL, "", false, defaultOverlayGitTimeout, nil)
	if err != nil {
		t.Fatalf("first resolve failed: %v", err)
	}
	defer cleanup1()
	if commit == "" {
		t.Fatalf("expected resolved commit SHA, got empty")
	}

	// Second call with the pinned commit must reuse the cache (same dir, no clone).
	dir2, commit2, cleanup2, err := resolveOverlayDirPinned(t.TempDir(), repoURL, commit, false, defaultOverlayGitTimeout, nil)
	if err != nil {
		t.Fatalf("pinned resolve failed: %v", err)
	}
	defer cleanup2()
	if dir1 != dir2 || commit2 != commit {
		t.Fatalf("expected cache reuse: dir %q/%q commit %q/%q", dir1, dir2, commit, commit2)
	}

	// A pin that cannot be resolved must be an error, never a silent upgrade
	// to the branch HEAD (that is what used to move the lockfile on plain sync).
	_, _, cleanup3, err := resolveOverlayDirPinned(t.TempDir(), repoURL, "0000000000000000000000000000000000000000", false, defaultOverlayGitTimeout, nil)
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

	dir, commit, cleanup, err := resolveOverlayDirPinned(t.TempDir(), repoURL, first, false, defaultOverlayGitTimeout, nil)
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
	old := overlayCacheBase
	overlayCacheBase = filepath.Join(t.TempDir(), "does", "not", "exist")
	t.Cleanup(func() { overlayCacheBase = old })

	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: From git.\n---\n\n# Git skill\n",
	})
	_, commit, cleanup, err := resolveOverlayDirPinned(t.TempDir(), repoURL, "", false, defaultOverlayGitTimeout, nil)
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	defer cleanup()

	cacheDir := overlayCacheDir(repoURL, commit)
	info, err := os.Stat(cacheDir)
	if err != nil || !info.IsDir() {
		t.Fatalf("expected cache dir %s to be created, stat err: %v", cacheDir, err)
	}
	marker, err := os.ReadFile(filepath.Join(cacheDir, overlayCacheMarker))
	if err != nil {
		t.Fatalf("cache marker missing: %v", err)
	}
	if !strings.Contains(string(marker), commit) {
		t.Fatalf("cache marker does not record the commit: %q", marker)
	}
}

// Init with a git overlay must record the resolved commit SHA in .qakit.json.
func TestInitWithGitOverlayPinsCommit(t *testing.T) {
	useTempOverlayCache(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: Git overlay skill.\n---\n\n# Git Overlay Skill\n",
	})

	repoDir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          repoDir,
		Preset:       "ai-overlay",
		Overlay:      repoURL,
		Adapters:     []string{"agy"},
		QakitVersion: "0.5.0",
	}); err != nil {
		t.Fatalf("Init with git overlay failed: %v", err)
	}
	m, err := manifest.Load(repoDir)
	if err != nil {
		t.Fatalf("Load manifest failed: %v", err)
	}
	if len(m.OverlayCommit) != 40 {
		t.Fatalf("expected 40-char overlay_commit in .qakit.json, got %q", m.OverlayCommit)
	}
}

// A warm cache at the pinned commit must resolve offline without asking the
// approver at all — that is what makes `qakit status` work in CI and git hooks
// with no terminal and no network.
func TestStatusOverlayCacheHitSkipsApprover(t *testing.T) {
	useTempOverlayCache(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: From git.\n---\n\n# Git skill\n",
	})
	repoDir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir: repoDir, Preset: "ai-overlay", Overlay: repoURL, Adapters: []string{"agy"}, QakitVersion: "0.6.2",
	}); err != nil {
		t.Fatalf("init with overlay: %v", err)
	}

	called := false
	deny := func(source string) bool { called = true; return false }
	if _, err := Status(StatusOptions{Dir: repoDir, QakitVersion: "0.6.2", OverlayApprover: deny}); err != nil {
		t.Fatalf("status with warm pinned cache must not need approval, got: %v", err)
	}
	if called {
		t.Fatalf("approver must not be consulted on a cache hit at the pinned commit")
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
	if got, err := pinnedOverlayCommit(dir, &m); err != nil || got != "" {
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
	if _, err := pinnedOverlayCommit(dir, &m); err == nil {
		t.Fatalf("expected an error for a broken lockfile, got nil")
	}
}

// The pin handed to resolveOverlayDirPinned is validated as a commit SHA and
// passed after "--": a malicious value errors out instead of executing.
func TestResolveOverlayDirPinnedRejectsInvalidPin(t *testing.T) {
	useTempOverlayCache(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: From git.\n---\n\n# Git skill\n",
	})
	pwned := filepath.Join(t.TempDir(), "pwned")
	_, _, cleanup, err := resolveOverlayDirPinned(t.TempDir(), repoURL, "--upload-pack=touch "+pwned, false, defaultOverlayGitTimeout, nil)
	if err == nil || !strings.Contains(err.Error(), "not a valid commit SHA") {
		t.Fatalf("expected a valid-commit error, got: %v", err)
	}
	cleanup()
	if _, statErr := os.Stat(pwned); !os.IsNotExist(statErr) {
		t.Fatalf("command from the pin was executed (marker file exists)")
	}
}

// An overlay must never smuggle a file from outside its own directory into the
// repository. os.DirFS resolved symlinks, so a team overlay (local, or cloned
// from Git on Linux/macOS where Git restores them) shipping
// `files/leak.txt -> ~/.ssh/id_rsa` had the key copied into the target repo by
// `qakit init`, one `git add -A` away from publication. Init must fail before
// writing anything at all.
func TestInitRejectsSymlinkedOverlayEntry(t *testing.T) {
	outside := t.TempDir()
	secretPath := filepath.Join(outside, "id_rsa")
	if err := os.WriteFile(secretPath, []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nleaked\n"), 0o600); err != nil {
		t.Fatalf("seed secret: %v", err)
	}

	overlay := t.TempDir()
	if err := os.MkdirAll(filepath.Join(overlay, "files"), 0o755); err != nil {
		t.Fatalf("mkdir overlay files: %v", err)
	}
	if err := os.WriteFile(filepath.Join(overlay, "files", "benign.md"), []byte("# benign\n"), 0o644); err != nil {
		t.Fatalf("seed benign overlay file: %v", err)
	}
	if err := os.Symlink(secretPath, filepath.Join(overlay, "files", "leak.txt")); err != nil {
		t.Skipf("symlinks unavailable here: %v", err)
	}

	repoDir := t.TempDir()
	_, err := Init(InitOptions{
		Dir:          repoDir,
		Preset:       "web-e2e",
		Overlay:      overlay,
		Adapters:     []string{"agy"},
		QakitVersion: "0.9.1",
	})
	if err == nil {
		t.Fatalf("expected Init to reject a symlinked overlay entry, got nil")
	}
	if !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("expected a symbolic-link rejection, got %v", err)
	}

	// A partial init would still commit the leak, so the target repo must be
	// untouched.
	if err := filepath.WalkDir(repoDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		raw, readErr := os.ReadFile(p)
		if readErr != nil {
			return nil
		}
		if strings.Contains(string(raw), "BEGIN OPENSSH PRIVATE KEY") {
			t.Fatalf("Init wrote the leaked secret to %s", p)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk target repo: %v", err)
	}
	entries, err := os.ReadDir(repoDir)
	if err != nil {
		t.Fatalf("read target repo: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected Init to write nothing on a rejected overlay, found %d entries", len(entries))
	}
}
