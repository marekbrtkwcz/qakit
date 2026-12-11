package engine

import "github.com/marekbrtkwcz/qakit/internal/engine/dirlock"

// lockDir takes the in-process mutex for dir and returns the unlock function.
func lockDir(dir string) func() {
	return dirlock.Lock(dir)
}
