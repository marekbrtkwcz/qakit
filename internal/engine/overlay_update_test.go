package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine/overlay"
	"github.com/marekbrtkwcz/qakit/internal/lockfile"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// commitOverlayChange writes rel in the overlay repo and commits it, returning
// the new commit SHA.
func commitOverlayChange(t *testing.T, repoDir, rel, content string) string {
	t.Helper()
	p := filepath.Join(repoDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repoDir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=qakit-test", "GIT_AUTHOR_EMAIL=qakit-test@example.com",
			"GIT_COMMITTER_NAME=qakit-test", "GIT_COMMITTER_EMAIL=qakit-test@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("add", ".")
	runGit("commit", "-qm", "overlay change")
	return runGit("rev-parse", "HEAD")
}

// TestInitWritesOverlayLockfile: init with a git overlay records the resolved
// commit in .qakit.overlay.lock (source of truth) and mirrors it into
// .qakit.json for older binaries.
func TestInitWritesOverlayLockfile(t *testing.T) {
	useTempOverlayCache(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: Git overlay skill.\n---\n\n# Git Overlay Skill\n",
	})

	dir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Overlay:      repoURL,
		Adapters:     []string{"agy"},
		QakitVersion: "0.6.1",
	}); err != nil {
		t.Fatalf("Init with git overlay failed: %v", err)
	}

	lf, err := lockfile.Load(dir)
	if err != nil {
		t.Fatalf("load lockfile: %v", err)
	}
	if lf.Overlay == nil || lf.Overlay.Source != repoURL {
		t.Fatalf("lockfile must record the overlay source, got %+v", lf.Overlay)
	}
	if !lockfile.ValidCommit(lf.Commit()) {
		t.Fatalf("lockfile commit %q is not a git object name", lf.Commit())
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if m.OverlayCommit != lf.Commit() {
		t.Fatalf("manifest overlay_commit %q must mirror the lockfile pin %q", m.OverlayCommit, lf.Commit())
	}
	if LockedOverlayCommit(dir) != lf.Commit() {
		t.Fatalf("LockedOverlayCommit must report the pinned commit")
	}
}

// TestStatusUsesLockfilePinOffline: after init the lockfile pin (not the
// manifest field) is enough to reuse the cached clone with the upstream
// repository gone — the pre-commit hook keeps working offline.
func TestStatusUsesLockfilePinOffline(t *testing.T) {
	useTempOverlayCache(t)
	repoDir, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: Git overlay skill.\n---\n\n# Git Overlay Skill\n",
	})

	dir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Overlay:      repoURL,
		Adapters:     []string{"agy"},
		QakitVersion: "0.6.1",
	}); err != nil {
		t.Fatalf("Init with git overlay failed: %v", err)
	}

	// Simulate a manifest written before the lockfile existed: no overlay_commit.
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	m.OverlayCommit = ""
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	// Upstream disappears: only the cache keyed by the lockfile commit is left.
	if err := os.RemoveAll(repoDir); err != nil {
		t.Fatalf("remove upstream repo: %v", err)
	}

	res, err := Status(StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("offline Status with lockfile pin failed: %v", err)
	}
	if res.HasDrift() {
		t.Fatalf("expected no drift from the cached pinned overlay, got %+v", res)
	}
}

// TestOverlayUpdateMovesPinAndResyncs: update is the only operation that moves
// the pin; it fetches the new upstream commit, rewrites the lockfile, prunes
// stale caches, and re-applies changed overlay content.
func TestOverlayUpdateMovesPinAndResyncs(t *testing.T) {
	useTempOverlayCache(t)
	repoDir, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: Git overlay skill.\n---\n\n# Git Overlay Skill v1\n",
	})

	dir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Overlay:      repoURL,
		Adapters:     []string{"agy"},
		QakitVersion: "0.6.1",
	}); err != nil {
		t.Fatalf("Init with git overlay failed: %v", err)
	}
	first, err := lockfile.Load(dir)
	if err != nil {
		t.Fatalf("load lockfile: %v", err)
	}
	if first.Commit() == "" {
		t.Fatal("expected an initial pin")
	}

	newCommit := commitOverlayChange(t, repoDir, "skills/team-git/SKILL.md",
		"---\nname: team-git\ndescription: Git overlay skill.\n---\n\n# Git Overlay Skill v2\n")

	// Still pinned: status renders the old commit, no drift surfaces.
	if _, err := Status(StatusOptions{Dir: dir}); err != nil {
		t.Fatalf("status before update failed: %v", err)
	}

	res, err := OverlayUpdate(OverlayUpdateOptions{Dir: dir, QakitVersion: "0.6.1"})
	if err != nil {
		t.Fatalf("OverlayUpdate failed: %v", err)
	}
	if !res.Changed || res.Commit != newCommit || res.PreviousCommit != first.Commit() {
		t.Fatalf("expected pin move %s -> %s, got %+v", first.Commit(), newCommit, res)
	}

	updated, err := lockfile.Load(dir)
	if err != nil {
		t.Fatalf("load lockfile after update: %v", err)
	}
	if updated.Commit() != newCommit {
		t.Fatalf("lockfile pin = %q, want %q", updated.Commit(), newCommit)
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if m.OverlayCommit != newCommit {
		t.Fatalf("manifest overlay_commit = %q, want %q", m.OverlayCommit, newCommit)
	}
	skill, err := os.ReadFile(filepath.Join(dir, ".agents", "skills", "team-git", "SKILL.md"))
	if err != nil {
		t.Fatalf("read re-synced skill: %v", err)
	}
	if !strings.Contains(string(skill), "Git Overlay Skill v2") {
		t.Fatalf("overlay update must re-apply the new content, got:\n%s", skill)
	}

	// Stale caches for the source are pruned: one commit-keyed clone remains.
	if dirs := countOverlayCacheDirs(t); dirs != 1 {
		t.Fatalf("expected 1 cached clone after update, got %d", dirs)
	}

	// A second update is a no-op that keeps the pin.
	again, err := OverlayUpdate(OverlayUpdateOptions{Dir: dir, QakitVersion: "0.6.1"})
	if err != nil {
		t.Fatalf("second OverlayUpdate failed: %v", err)
	}
	if again.Changed || again.Commit != newCommit || again.PreviousCommit != newCommit {
		t.Fatalf("expected an up-to-date second update, got %+v", again)
	}
}

func countOverlayCacheDirs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(overlay.CacheRoot())
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("read overlay cache: %v", err)
	}
	return len(entries)
}

func TestOverlayUpdateWithoutOverlayFails(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "0.6.1",
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	_, err := OverlayUpdate(OverlayUpdateOptions{Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "no overlay configured") {
		t.Fatalf("expected a 'no overlay configured' error, got %v", err)
	}
}

func TestOverlayUpdateLocalOverlayResyncs(t *testing.T) {
	overlayDir := t.TempDir()
	skillDir := filepath.Join(overlayDir, "skills", "team-local")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("mkdir overlay skill: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"),
		[]byte("---\nname: team-local\ndescription: Local overlay.\n---\n\n# Local v1\n"), 0o644); err != nil {
		t.Fatalf("write overlay skill: %v", err)
	}

	dir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Overlay:      overlayDir,
		Adapters:     []string{"agy"},
		QakitVersion: "0.6.1",
	}); err != nil {
		t.Fatalf("Init with local overlay failed: %v", err)
	}
	if _, err := os.Stat(lockfile.Path(dir)); !os.IsNotExist(err) {
		t.Fatalf("a local overlay has no commit to lock, but a lockfile exists")
	}

	// Edit the local overlay, then update: content is re-applied, no pin.
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"),
		[]byte("---\nname: team-local\ndescription: Local overlay.\n---\n\n# Local v2\n"), 0o644); err != nil {
		t.Fatalf("rewrite overlay skill: %v", err)
	}
	res, err := OverlayUpdate(OverlayUpdateOptions{Dir: dir, QakitVersion: "0.6.1"})
	if err != nil {
		t.Fatalf("OverlayUpdate (local) failed: %v", err)
	}
	if !res.Local || res.Commit != "" || res.Changed {
		t.Fatalf("expected a local overlay update without a pin, got %+v", res)
	}
	skill, err := os.ReadFile(filepath.Join(dir, ".agents", "skills", "team-local", "SKILL.md"))
	if err != nil {
		t.Fatalf("read re-synced local skill: %v", err)
	}
	if !strings.Contains(string(skill), "Local v2") {
		t.Fatalf("local overlay update must re-apply content, got:\n%s", skill)
	}
}

// TestOverlayClearedRemovesLockfile: --overlay none drops both the pin and the
// lockfile, so the repo cannot keep resolving a stale remote overlay.
func TestOverlayClearedRemovesLockfile(t *testing.T) {
	useTempOverlayCache(t)
	_, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: Git overlay skill.\n---\n\n# Git Overlay Skill\n",
	})

	dir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Overlay:      repoURL,
		Adapters:     []string{"agy"},
		QakitVersion: "0.6.1",
	}); err != nil {
		t.Fatalf("Init with git overlay failed: %v", err)
	}
	if _, err := os.Stat(lockfile.Path(dir)); err != nil {
		t.Fatalf("expected a lockfile after init: %v", err)
	}

	if _, err := Init(InitOptions{
		Dir:          dir,
		Overlay:      "none",
		Adapters:     []string{"agy"},
		QakitVersion: "0.6.1",
	}); err != nil {
		t.Fatalf("Init --overlay none failed: %v", err)
	}
	if _, err := os.Stat(lockfile.Path(dir)); !os.IsNotExist(err) {
		t.Fatalf("clearing the overlay must remove .qakit.overlay.lock")
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if m.Overlay != "" || m.OverlayCommit != "" {
		t.Fatalf("clearing the overlay must clear manifest fields, got %+v", m)
	}
}

func TestOverlayUpdateApproverDenied(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.6.1",
		Preset:        "ai-overlay",
		Overlay:       "https://example.com/team/overlay.git",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	_, err := OverlayUpdate(OverlayUpdateOptions{
		Dir:             dir,
		OverlayApprover: func(string) bool { return false },
	})
	if err == nil || !strings.Contains(err.Error(), "was not approved") {
		t.Fatalf("expected an approval error, got %v", err)
	}
}
