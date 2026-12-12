package dirlock

import (
	"path/filepath"
	"sync"
	"time"
)

// dirLocks serializes workflows per target directory. The MCP server dispatches
// tool calls concurrently, so two qakit_add calls used to race on the same
// .qakit.json read-modify-write and one change was silently lost. Keyed by the
// absolute directory so different repositories still run in parallel.
//
// PruneIdle removes entries whose mutex is not currently held, so a long-lived
// `qakit mcp` process does not leak a mutex per repository it ever touched.
var dirLocks sync.Map // map[string]*sync.Mutex

// Lock takes the in-process mutex for dir and returns the unlock function.
func Lock(dir string) func() {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = filepath.Clean(dir)
	}
	key := filepath.Clean(abs)
	l, _ := dirLocks.LoadOrStore(key, &sync.Mutex{})
	mu := l.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// PruneIdle removes lock entries that are not currently held. It is safe to
// call concurrently with Lock: a mutex that is locked (or about to be locked
// by a goroutine that already loaded it) is skipped via TryLock. Call it
// periodically from long-lived processes (e.g. the MCP server) to bound memory.
func PruneIdle() {
	dirLocks.Range(func(k, v any) bool {
		mu := v.(*sync.Mutex)
		if mu.TryLock() {
			// Not held by anyone: only delete if the stored value is still
			// this mutex, so a concurrent LoadOrStore replacement is not clobbered.
			if current, ok := dirLocks.Load(k); ok && current == v {
				dirLocks.Delete(k)
			}
			mu.Unlock()
		}
		return true
	})
}

// ResetForTest clears all locks. Test-only: production code never calls it.
func ResetForTest() {
	dirLocks.Range(func(k, _ any) bool {
		dirLocks.Delete(k)
		return true
	})
}

// maxPruneInterval bounds how often the MCP server prunes idle locks.
const maxPruneInterval = 5 * time.Minute

// lastPrune tracks the last PruneIdle call for the MCP server's ticker.
var (
	pruneMu   sync.Mutex
	lastPrune time.Time
)

// MaybePrune calls PruneIdle at most once per maxPruneInterval. Cheap to call
// on every Lock acquisition in a long-lived process; the time check is the only
// cost when pruning is not due.
func MaybePrune() {
	pruneMu.Lock()
	if time.Since(lastPrune) < maxPruneInterval {
		pruneMu.Unlock()
		return
	}
	lastPrune = time.Now()
	pruneMu.Unlock()
	PruneIdle()
}
