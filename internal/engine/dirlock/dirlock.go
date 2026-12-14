package dirlock

import (
	"path/filepath"
	"runtime"
	"strings"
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
//
// After acquiring the mutex it re-checks that the entry is still the one stored
// under key: PruneIdle may have evicted it between LoadOrStore and Lock (the
// pruner saw TryLock succeed because nobody held the mutex yet). If the entry
// was evicted, the lock is released and the lookup retried, so two goroutines
// can never hold different mutexes for the same directory.
func Lock(dir string) func() {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = filepath.Clean(dir)
	}
	if resolved, rerr := filepath.EvalSymlinks(abs); rerr == nil {
		abs = resolved
	}
	key := filepath.Clean(abs)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}

	for {
		l, _ := dirLocks.LoadOrStore(key, &sync.Mutex{})
		mu := l.(*sync.Mutex)
		mu.Lock()
		// Re-check under the lock: PruneIdle may have deleted this entry
		// after we loaded it but before we locked it. If so, release and retry.
		if current, ok := dirLocks.Load(key); ok && current == mu {
			return mu.Unlock
		}
		mu.Unlock()
		// Entry was pruned mid-flight; retry with a fresh LoadOrStore.
	}
}

// PruneIdle removes lock entries that are not currently held. It is safe to
// call concurrently with Lock: a mutex that is locked (or about to be locked
// by a goroutine that already loaded it) is skipped via TryLock. The Lock
// re-check after mu.Lock() closes the remaining race where a goroutine loaded
// the entry, the pruner evicted it (TryLock succeeded because nobody held the
// mutex yet), and the goroutine then locked the orphaned mutex.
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

// ResetForTest clears all locks and the prune interval so a test can observe
// MaybePrune on its first call. Test-only: production code never calls it.
func ResetForTest() {
	dirLocks.Range(func(k, _ any) bool {
		dirLocks.Delete(k)
		return true
	})
	pruneMu.Lock()
	lastPrune = time.Time{}
	pruneMu.Unlock()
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
