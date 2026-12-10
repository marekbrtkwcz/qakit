//go:build windows

package manifest

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Regression: another process briefly holding the target open (virus scanner,
// indexer) made the rename fail with "Access is denied".
func TestWriteFileAtomicSurvivesBrieflyLockedTarget(t *testing.T) {
	target := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		t.Fatal(err)
	}
	// Open without FILE_SHARE_DELETE, which blocks replacing the file.
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ,
		nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("lock target: %v", err)
	}
	locked := true
	unlock := func() {
		if locked {
			locked = false
			_ = syscall.CloseHandle(handle)
		}
	}
	t.Cleanup(unlock)

	// Release the lock while the writer waits before its first retry.
	origSleep := renameSleep
	t.Cleanup(func() { renameSleep = origSleep })
	retried := false
	renameSleep = func(d time.Duration) {
		retried = true
		unlock()
		origSleep(d)
	}

	if err := WriteFileAtomic(target, []byte("new"), 0o644); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	if !retried {
		t.Fatal("lock did not block the rename; test proves nothing")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "new" {
		t.Fatalf("content %q, err %v", got, err)
	}
}
