package dirlock

import "testing"

func lockEntryCount() int {
	n := 0
	dirLocks.Range(func(_, _ any) bool {
		n++
		return true
	})
	return n
}

func TestMaybePruneDropsIdleLocksAndKeepsHeldOnes(t *testing.T) {
	ResetForTest()
	t.Cleanup(ResetForTest)

	idle := Lock("repo-idle")
	idle()
	held := Lock("repo-held")
	defer held()

	if got := lockEntryCount(); got != 2 {
		t.Fatalf("expected 2 lock entries, got %d", got)
	}
	MaybePrune()
	if got := lockEntryCount(); got != 1 {
		t.Fatalf("MaybePrune must drop the idle entry and keep the held one, got %d entries", got)
	}
}

func TestMaybePruneRunsAtMostOncePerInterval(t *testing.T) {
	ResetForTest()
	t.Cleanup(ResetForTest)

	// After a reset the first call is due: it prunes and starts the interval.
	MaybePrune()

	idle := Lock("repo-created-after-first-prune")
	idle()
	if got := lockEntryCount(); got != 1 {
		t.Fatalf("expected the idle entry to exist, got %d", got)
	}
	MaybePrune()
	if got := lockEntryCount(); got != 1 {
		t.Fatalf("a second MaybePrune inside the interval must not prune, got %d entries", got)
	}
}
