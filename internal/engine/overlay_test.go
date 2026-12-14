package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine/overlay"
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
	t.Cleanup(overlay.SetCacheBaseForTest(t.TempDir()))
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

// An overlay must never smuggle a file from outside its own directory into the
// repository. os.DirFS resolved symlinks, so a team overlay (local, or cloned
// from Git on Linux/macOS where Git restores them) shipping
// `files/leak.txt -> ~/.ssh/id_rsa` had the key copied into the target repo by
// `qakit init`, one `git add -A` away from publication. Init must fail before
// writing anything at all.
func TestInitRejectsSymlinkedOverlayEntry(t *testing.T) {
	outside := t.TempDir()
	secretPath := filepath.Join(outside, "id_rsa")
	// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="synthetic key fixture proving symlink escapes cannot leak secret files"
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
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="Windows without symlink privilege; covered on Linux and macOS CI"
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
