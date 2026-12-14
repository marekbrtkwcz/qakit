package dirlock

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLockSerializesSameDirectoryAndNormalizesPath(t *testing.T) {
	dir := t.TempDir()
	// Equivalent path with redundant segments must map to the same lock. Built
	// by string concatenation (not filepath.Join, which would already clean
	// it) so Lock itself has to normalize the key.
	sep := string(filepath.Separator)
	equiv := dir + sep + "." + sep + "sub" + sep + ".."
	if equiv == filepath.Clean(equiv) {
		t.Fatalf("test path %q must be unclean to exercise normalization", equiv)
	}

	var active atomic.Int32
	var maxActive atomic.Int32
	var wg sync.WaitGroup

	for i := 0; i < 6; i++ {
		wg.Add(1)
		target := dir
		if i%2 == 1 {
			target = equiv
		}
		go func(p string) {
			defer wg.Done()
			unlock := Lock(p)
			defer unlock()
			cur := active.Add(1)
			for {
				prev := maxActive.Load()
				if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
					break
				}
			}
			// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="hold dirlock briefly so concurrent goroutines contend on the same key"
			time.Sleep(5 * time.Millisecond)
			active.Add(-1)
		}(target)
	}
	wg.Wait()

	if got := maxActive.Load(); got != 1 {
		t.Fatalf("expected at most 1 concurrent holder for the same directory, got %d", got)
	}
}

func TestLockAllowsDifferentDirectoriesInParallel(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	unlockA := Lock(dirA)
	defer unlockA()

	acquiredB := make(chan struct{})
	go func() {
		unlockB := Lock(dirB)
		defer unlockB()
		close(acquiredB)
	}()

	select {
	case <-acquiredB:
	case <-time.After(2 * time.Second):
		t.Fatalf("Lock on a different directory blocked while dirA was held")
	}
}

// TestLockPruneIdleRace verifies that PruneIdle cannot cause two goroutines
// to hold different mutexes for the same directory: Lock re-checks the map
// after acquiring the mutex and retries if the entry was evicted.
func TestLockPruneIdleRace(t *testing.T) {
	dir := t.TempDir()

	var active atomic.Int32
	var maxActive atomic.Int32
	var wg sync.WaitGroup

	// Hammer Lock + PruneIdle concurrently: the pruner evicts idle entries
	// while new goroutines keep loading and locking.
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock := Lock(dir)
			cur := active.Add(1)
			for {
				prev := maxActive.Load()
				if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
					break
				}
			}
			// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="hold dirlock briefly while PruneIdle runs concurrently"
			time.Sleep(time.Millisecond)
			active.Add(-1)
			unlock()
		}()
		// Prune between lock acquisitions.
		if i%5 == 0 {
			PruneIdle()
		}
	}
	wg.Wait()

	if got := maxActive.Load(); got > 1 {
		t.Fatalf("PruneIdle race: %d goroutines held the lock simultaneously for the same dir", got)
	}
}
