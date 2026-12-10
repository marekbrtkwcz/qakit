package manifest

import (
	"os"
	"time"
)

// renameBackoff lists the waits between rename attempts (~0.6s in total).
var renameBackoff = []time.Duration{
	10 * time.Millisecond,
	20 * time.Millisecond,
	40 * time.Millisecond,
	80 * time.Millisecond,
	160 * time.Millisecond,
	320 * time.Millisecond,
}

// Overridable in tests for deterministic unit testing.
var (
	renameFile        = os.Rename
	renameSleep       = time.Sleep
	isTransientRename = transientRenameError
)

// RenameWithRetry renames oldPath to newPath, retrying the transient failures
// handled by renameWithRetry. Exported for callers outside this package that
// publish directories atomically (e.g. the overlay cache).
func RenameWithRetry(oldPath, newPath string) error { return renameWithRetry(oldPath, newPath) }

// renameWithRetry renames oldPath to newPath, retrying errors that usually clear
// up on their own. On Windows a virus scanner or indexer that briefly holds the
// target open makes the rename fail; other platforms never retry.
func renameWithRetry(oldPath, newPath string) error {
	err := renameFile(oldPath, newPath)
	for _, wait := range renameBackoff {
		if err == nil || !isTransientRename(err) {
			return err
		}
		renameSleep(wait)
		err = renameFile(oldPath, newPath)
	}
	return err
}
