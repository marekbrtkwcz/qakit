package engine

import "github.com/marekbrtkwcz/qakit/internal/engine/dirlock"

// lockDir takes the in-process mutex for dir and returns the unlock function.
// It also triggers periodic pruning of idle locks so a long-lived process
// (e.g. `qakit mcp`) does not accumulate one mutex per repository.
func lockDir(dir string) func() {
	dirlock.MaybePrune()
	return dirlock.Lock(dir)
}
