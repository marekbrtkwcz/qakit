package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: From git.\n---\n\n# Git skill\n",
	})

	before := countOverlayTempDirs(t)
	dir, cleanup, err := resolveOverlayDir(t.TempDir(), repoURL)
	if err != nil {
		t.Fatalf("resolveOverlayDir git clone failed: %v", err)
	}
	defer cleanup()

	data, err := os.ReadFile(filepath.Join(dir, "skills", "team-git", "SKILL.md"))
	if err != nil {
		t.Fatalf("expected cloned skill in %s: %v", dir, err)
	}
	if !strings.Contains(string(data), "Git skill") {
		t.Fatalf("unexpected cloned content: %q", string(data))
	}

	cleanup()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected cleanup to remove %s, stat err=%v", dir, err)
	}
	if got := countOverlayTempDirs(t); got != before {
		t.Fatalf("leftover overlay temp dirs: before=%d after=%d", before, got)
	}
}

func TestResolveOverlayDirClonesGitBranch(t *testing.T) {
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
	orig := overlayGitTimeout
	t.Cleanup(func() { overlayGitTimeout = orig })
	// Deadline already expired before git starts: the clone must fail fast
	// instead of running to the default 60s.
	overlayGitTimeout = time.Nanosecond

	_, repoURL := initGitOverlayRepo(t, map[string]string{"README.md": "# overlay\n"})

	before := countOverlayTempDirs(t)
	start := time.Now()
	_, _, err := resolveOverlayDir(t.TempDir(), repoURL)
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
