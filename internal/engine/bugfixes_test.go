package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/lockfile"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestSafeJoinRejectsUncleanedSymlinkBypassAndDot(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	linkPath := filepath.Join(dir, "evil_link")
	if err := os.Symlink(outside, linkPath); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (Windows without symlink privilege); behavior covered on Linux and macOS CI"
		t.Skipf("symlinks unavailable: %v", err)
	}

	if _, err := safeJoin(dir, "missing/../evil_link/escape.txt"); err == nil {
		t.Fatalf("expected safeJoin to reject uncleaned path traversing through symlink")
	}
	if _, err := safeJoin(dir, "."); err == nil {
		t.Fatalf("expected safeJoin to reject '.'")
	}
}

func TestComputeDriftDoesNotSilentlyOverwriteUnmanagedToManagedTransition(t *testing.T) {
	dir := t.TempDir()
	userContent := []byte("user customized content\n")
	if err := os.WriteFile(filepath.Join(dir, "config.md"), userContent, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	prev := manifest.Manifest{
		Files: map[string]manifest.FileEntry{
			"config.md": {
				SHA256:  contentHash(userContent),
				Managed: false,
			},
		},
	}
	planned := map[string]adapter.PlannedFile{
		"config.md": {
			Path:    "config.md",
			Content: []byte("new managed template\n"),
			Managed: true,
		},
	}

	entries, err := computeDrift(dir, []string{"config.md"}, planned, prev)
	if err != nil {
		t.Fatalf("computeDrift: %v", err)
	}
	if len(entries) != 1 || entries[0].State != StatusModified {
		t.Fatalf("expected StatusModified for unmanaged->managed transition, got %+v", entries)
	}
}

func TestUnifiedDiffTrailingNewlineOnlyDrift(t *testing.T) {
	diff := unifiedDiff("file.txt", "hello", "hello\n")
	if diff == "" {
		t.Fatalf("expected non-empty diff for trailing-newline-only change")
	}
	if !strings.Contains(diff, "No newline at end of file") {
		t.Fatalf("expected newline marker in diff, got:\n%s", diff)
	}
}

func TestBrokenLockfileDoesNotBlockNonOverlayRepo(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := os.WriteFile(lockfile.Path(dir), []byte("{corrupt json"), 0o644); err != nil {
		t.Fatalf("write corrupt lockfile: %v", err)
	}

	if _, err := Status(StatusOptions{Dir: dir}); err != nil {
		t.Fatalf("Status should ignore corrupt lockfile when no overlay is configured, got: %v", err)
	}
}

func TestDetectStackWithGlobMetacharactersInDirPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "repo[1]")
	if err := os.MkdirAll(filepath.Join(dir, "datasets"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "datasets", "golden.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	det := DetectStack(dir)
	if det.Preset != "llm-evals" {
		t.Fatalf("DetectStack(%q) = %q, want llm-evals", dir, det.Preset)
	}
}
