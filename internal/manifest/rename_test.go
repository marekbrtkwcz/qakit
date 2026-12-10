package manifest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var errTransient = errors.New("transient")

// stubRename makes the first failures renames fail with err, then performs real
// renames. It returns the attempt counter and the recorded waits.
func stubRename(t *testing.T, failures int, err error) (attempts *int, waits *[]time.Duration) {
	t.Helper()
	origRename, origSleep, origTransient := renameFile, renameSleep, isTransientRename
	t.Cleanup(func() { renameFile, renameSleep, isTransientRename = origRename, origSleep, origTransient })

	attempts, waits = new(int), new([]time.Duration)
	renameFile = func(oldPath, newPath string) error {
		*attempts++
		if *attempts <= failures {
			return err
		}
		return os.Rename(oldPath, newPath)
	}
	renameSleep = func(d time.Duration) { *waits = append(*waits, d) }
	isTransientRename = func(err error) bool { return errors.Is(err, errTransient) }
	return attempts, waits
}

func TestWriteFileAtomicRetriesTransientRename(t *testing.T) {
	// Including success on the very last allowed attempt.
	for _, failures := range []int{0, 1, len(renameBackoff)} {
		attempts, waits := stubRename(t, failures, errTransient)
		dir := t.TempDir()
		target := filepath.Join(dir, "f.txt")
		if err := WriteFileAtomic(target, []byte("new"), 0o644); err != nil {
			t.Fatalf("%d failures: %v", failures, err)
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != "new" {
			t.Fatalf("%d failures: content %q, err %v", failures, got, err)
		}
		if *attempts != failures+1 || len(*waits) != failures {
			t.Fatalf("%d failures: %d attempts, waits %v", failures, *attempts, *waits)
		}
		assertNoTempLeftovers(t, dir)
	}
}

func TestWriteFileAtomicGivesUpAndKeepsOriginal(t *testing.T) {
	permanent := errors.New("permanent")
	for _, tt := range []struct {
		name         string
		err          error
		wantAttempts int
	}{
		{"transient error that never clears", errTransient, len(renameBackoff) + 1},
		{"permanent error is not retried", permanent, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			attempts, _ := stubRename(t, 1000, tt.err)
			dir := t.TempDir()
			target := filepath.Join(dir, "f.txt")
			if err := os.WriteFile(target, []byte("original"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := WriteFileAtomic(target, []byte("new"), 0o644); !errors.Is(err, tt.err) {
				t.Fatalf("got error %v, want %v", err, tt.err)
			}
			if *attempts != tt.wantAttempts {
				t.Fatalf("got %d attempts, want %d", *attempts, tt.wantAttempts)
			}
			if got, err := os.ReadFile(target); err != nil || string(got) != "original" {
				t.Fatalf("original changed: %q, err %v", got, err)
			}
			assertNoTempLeftovers(t, dir)
		})
	}
}

// RenameWithRetry is used by the overlay cache to publish a cloned directory;
// a transient failure on the first attempt must not degrade to a temp copy.
func TestRenameWithRetryMovesDirectory(t *testing.T) {
	attempts, waits := stubRename(t, 1, errTransient)

	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	dst := filepath.Join(dir, "dst")

	if err := RenameWithRetry(src, dst); err != nil {
		t.Fatalf("RenameWithRetry failed: %v", err)
	}
	if *attempts != 2 || len(*waits) != 1 {
		t.Fatalf("expected one retry, got %d attempts and waits %v", *attempts, *waits)
	}
	if _, err := os.Stat(filepath.Join(dst, "SKILL.md")); err != nil {
		t.Fatalf("expected the directory moved into place: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("expected the source to be gone, stat err = %v", err)
	}

	// A permanent error is returned, not swallowed, so the caller can fall back
	// deliberately instead of silently losing the cache.
	permanent := errors.New("permanent")
	_, _ = stubRename(t, len(renameBackoff)+5, permanent)
	src2 := filepath.Join(dir, "src2")
	if err := os.MkdirAll(src2, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := RenameWithRetry(src2, filepath.Join(dir, "dst2")); err == nil {
		t.Fatalf("expected a permanent rename error to surface")
	}
}
