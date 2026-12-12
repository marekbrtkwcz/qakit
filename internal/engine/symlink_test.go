package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

// symlinkOrSkip creates link -> target, skipping where the OS refuses
// (Windows without Developer Mode / SeCreateSymbolicLinkPrivilege).
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (Windows without symlink privilege); behavior covered on Linux and macOS CI"
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			n++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return n
}

// A symlinked directory inside the repo must never let init write managed
// files outside the repository.
func TestInitRefusesSymlinkedParentDirectory(t *testing.T) {
	repo, outside := t.TempDir(), t.TempDir()
	symlinkOrSkip(t, outside, filepath.Join(repo, ".claude"))

	_, err := engine.Init(engine.InitOptions{Dir: repo, Preset: "ai-overlay", Adapters: []string{"claude"}, QakitVersion: "test"})
	if err == nil || !strings.Contains(err.Error(), "symbolic link") || !strings.Contains(err.Error(), ".claude") {
		t.Fatalf("expected a symbolic-link refusal naming .claude, got %v", err)
	}
	if n := countFiles(t, outside); n != 0 {
		t.Fatalf("init wrote %d file(s) outside the repository through the symlink", n)
	}
}

// After a clean init, swapping a managed directory for a symlink must make
// status and sync fail instead of reading or writing through it.
func TestStatusAndSyncRefuseSymlinkSwappedAfterInit(t *testing.T) {
	repo, outside := t.TempDir(), t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: repo, Preset: "ai-overlay", Adapters: []string{"claude"}, QakitVersion: "test"}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(repo, ".claude")); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(outside, "agents", "qa-writer.md")
	if err := os.MkdirAll(filepath.Dir(secret), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secret, []byte("outside secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, outside, filepath.Join(repo, ".claude"))

	if _, err := engine.Status(engine.StatusOptions{Dir: repo}); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("status: expected a symbolic-link refusal, got %v", err)
	}
	if _, err := engine.Sync(engine.SyncOptions{Dir: repo, Force: true}); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("sync --force: expected a symbolic-link refusal, got %v", err)
	}
	got, err := os.ReadFile(secret)
	if err != nil || string(got) != "outside secret\n" {
		t.Fatalf("file outside the repository was modified: %q, %v", got, err)
	}
	if n := countFiles(t, outside); n != 1 {
		t.Fatalf("sync wrote into the symlink target: %d file(s), want 1", n)
	}
}

// A symlink at the managed file itself is refused too: diff/status would
// otherwise read (and print) the content of the link target.
func TestStatusRefusesSymlinkedManagedFile(t *testing.T) {
	repo, outside := t.TempDir(), t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: repo, Preset: "ai-overlay", Adapters: []string{"claude"}, QakitVersion: "test"}); err != nil {
		t.Fatalf("init: %v", err)
	}
	managed := filepath.Join(repo, ".claude", "agents", "qa-writer.md")
	target := filepath.Join(outside, "id_rsa")
	if err := os.WriteFile(target, []byte("PRIVATE KEY\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(managed); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, target, managed)

	if _, err := engine.Diff(engine.DiffOptions{Dir: repo}); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("diff: expected a symbolic-link refusal, got %v", err)
	}
}

// The repository root itself may be reached through a symlink (e.g.
// /home -> /var/home on Fedora Atomic); that must keep working.
func TestInitAllowsSymlinkedRepositoryRoot(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "repo-link")
	symlinkOrSkip(t, real, link)

	if _, err := engine.Init(engine.InitOptions{Dir: link, Preset: "ai-overlay", Adapters: []string{"claude"}, QakitVersion: "test"}); err != nil {
		t.Fatalf("init through a symlinked root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(real, ".qakit.json")); err != nil {
		t.Fatalf("manifest not written into the real root: %v", err)
	}
}
