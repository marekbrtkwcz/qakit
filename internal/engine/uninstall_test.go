package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/lockfile"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestUninstallPreservesUnmanagedAndHandlesConflicts(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy", "claude"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	// Write a lockfile to verify Uninstall removes it alongside .qakit.json.
	if err := lockfile.Save(dir, lockfile.File{
		Overlay: &lockfile.Overlay{
			Source: "https://example.com/overlay.git",
			Commit: strings.Repeat("a", 40),
		},
	}); err != nil {
		t.Fatalf("lockfile.Save: %v", err)
	}

	// Dry-run must not remove anything.
	dryRes, err := Uninstall(UninstallOptions{Dir: dir, DryRun: true})
	if err != nil {
		t.Fatalf("Uninstall dry-run: %v", err)
	}
	if dryRes.ManifestRemoved || dryRes.Conflicts != 0 {
		t.Fatalf("unexpected dry-run result: %+v", dryRes)
	}
	if _, err := os.Stat(filepath.Join(dir, manifest.FileName)); err != nil {
		t.Fatalf("dry-run removed manifest: %v", err)
	}

	// Edit a managed file locally: uninstall without --force must preserve it and report a conflict.
	managedFile := filepath.Join(dir, ".claude", "agents", "qa-planner.md")
	if err := os.WriteFile(managedFile, []byte("local edit\n"), 0o644); err != nil {
		t.Fatalf("edit managed file: %v", err)
	}
	res, err := Uninstall(UninstallOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Uninstall with conflict: %v", err)
	}
	if res.Conflicts != 1 || res.ManifestRemoved {
		t.Fatalf("expected 1 conflict and manifest retained, got %+v", res)
	}
	if _, err := os.Stat(managedFile); err != nil {
		t.Fatalf("locally edited managed file was deleted without --force: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatalf("AGENTS.md (unmanaged) was deleted: %v", err)
	}

	// Re-run with --force: removes the remaining managed file, empty dirs, .qakit.json, and .qakit.overlay.lock.
	forceRes, err := Uninstall(UninstallOptions{Dir: dir, Force: true})
	if err != nil {
		t.Fatalf("Uninstall --force: %v", err)
	}
	if forceRes.Conflicts != 0 || !forceRes.ManifestRemoved {
		t.Fatalf("expected clean force uninstall, got %+v", forceRes)
	}
	if _, err := os.Stat(managedFile); !os.IsNotExist(err) {
		t.Fatalf("expected managed file removed with --force, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude")); !os.IsNotExist(err) {
		t.Fatalf("expected empty .claude directory pruned, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, manifest.FileName)); !os.IsNotExist(err) {
		t.Fatalf("expected .qakit.json removed, stat err=%v", err)
	}
	if _, err := os.Stat(lockfile.Path(dir)); !os.IsNotExist(err) {
		t.Fatalf("expected .qakit.overlay.lock removed, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatalf("AGENTS.md must never be removed even with --force: %v", err)
	}
}

func TestUninstallRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	victim := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(victim, []byte("precious"), 0o644); err != nil {
		t.Fatalf("write victim: %v", err)
	}

	if _, err := Init(InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"claude"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	target := filepath.Join(dir, ".claude", "agents", "qa-planner.md")
	if err := os.Remove(target); err != nil {
		t.Fatalf("remove target: %v", err)
	}
	if err := os.Symlink(victim, target); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (Windows without symlink privilege); behavior covered on Linux and macOS CI"
		t.Skipf("symlinks unavailable: %v", err)
	}

	if _, err := Uninstall(UninstallOptions{Dir: dir, Force: true}); err == nil {
		t.Fatalf("expected Uninstall to refuse symlinked managed path")
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("outside victim file must not be deleted: %v", err)
	}
}

func TestUninstallWarnsAboutLeftoverHooksAndGitHooksPath(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(InitOptions{Dir: dir, Preset: "ai-overlay", Modules: []string{"hooks", "git-hooks"}, Adapters: []string{"claude"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	// Set git core.hooksPath=.githooks when git is available.
	hasGit := false
	if _, err := exec.LookPath("git"); err == nil {
		if err := exec.Command("git", "init", "-q", dir).Run(); err == nil {
			if err := exec.Command("git", "-C", dir, "config", "core.hooksPath", ".githooks").Run(); err == nil {
				hasGit = true
			}
		}
	}

	res, err := Uninstall(UninstallOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, ".claude/settings.json") {
		t.Fatalf("expected warning about .claude/settings.json hooks, got warnings: %v", res.Warnings)
	}
	if hasGit && !strings.Contains(joined, "core.hooksPath") {
		t.Fatalf("expected warning about git core.hooksPath, got warnings: %v", res.Warnings)
	}
}
