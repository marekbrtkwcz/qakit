package engine

import (
	"time"

	"github.com/marekbrtkwcz/qakit/internal/engine/overlay"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// OverlayApprover is consulted before an overlay source is fetched. Returning
// false aborts the operation. A nil approver allows every source (library
// default); the CLI installs one so a remote overlay recorded in a cloned
// .qakit.json is never fetched without explicit user consent.
type OverlayApprover = overlay.Approver

const defaultOverlayGitTimeout = overlay.DefaultGitTimeout

// IsRemoteOverlaySource reports whether source would be fetched via `git clone`.
// The CLI uses it to decide when an overlay needs explicit user approval.
func IsRemoteOverlaySource(source string) bool {
	return overlay.IsRemoteSource(source)
}

// WriteOverlayLock records the overlay pin in .qakit.overlay.lock, preserving
// resolvedAt when the pin did not move. An empty overlay, a local overlay, or
// an unresolved commit removes the lockfile.
func WriteOverlayLock(dir, source, commit string) error {
	return overlay.WriteLock(dir, source, commit)
}

func isGitOverlaySource(source string) bool {
	return overlay.IsRemoteSource(source)
}

func pinnedOverlayCommit(dir string, prev *manifest.Manifest) (string, error) {
	return overlay.PinnedCommit(dir, prev)
}

func pruneOverlayCache(source, keepCommit string) {
	overlay.PruneCache(source, keepCommit)
}

func resolveOverlayDirPinned(targetDir, source, pinnedCommit string, refresh bool, timeout time.Duration, approver OverlayApprover) (string, string, func(), error) {
	return overlay.ResolveDirPinned(targetDir, source, pinnedCommit, refresh, timeout, approver)
}

func resolveOverlayDirPinnedWithPolicy(targetDir, source, pinnedCommit string, refresh, forceRequireSigned bool, timeout time.Duration, approver OverlayApprover) (string, string, func(), error) {
	return overlay.ResolveDirPinnedWithPolicy(targetDir, source, pinnedCommit, refresh, forceRequireSigned, timeout, approver)
}
