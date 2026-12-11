package engine

import (
	"path/filepath"
	"sync"
)

// dirLocks serializes workflows per target directory. The MCP server dispatches
// tool calls concurrently, so two qakit_add calls used to race on the same
// .qakit.json read-modify-write and one change was silently lost. Keyed by the
// absolute directory so different repositories still run in parallel.
var dirLocks sync.Map // map[string]*sync.Mutex

// lockDir takes the in-process mutex for dir and returns the unlock function.
func lockDir(dir string) func() {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	key := filepath.Clean(abs)
	l, _ := dirLocks.LoadOrStore(key, &sync.Mutex{})
	mu := l.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}
