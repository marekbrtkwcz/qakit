package engine

import (
	"fmt"
	"sort"

	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// driftEntry is the single shared classification of one file, consumed by
// Status (counting), Diff (unified diffs), and reconcile (action planning).
type driftEntry struct {
	RelPath     string
	State       FileState
	Managed     bool
	Exists      bool
	SameContent bool
	Tracked     bool
	PrevSHA     string
	// Planned is the current embedded asset content (nil for orphans).
	Planned []byte
	// Disk is the raw on-disk content (nil when the file does not exist).
	Disk []byte
}

// computeDrift classifies every planned path against the disk state and the
// previous manifest. Status, Diff, and reconcile all build on this one pass so
// the three can never disagree about what a file's state is.
func computeDrift(dir string, paths []string, byPath map[string]adapter.PlannedFile, prev manifest.Manifest) ([]driftEntry, error) {
	entries := make([]driftEntry, 0, len(paths))
	for _, relPath := range paths {
		pf := byPath[relPath]
		fullPath, err := safeJoin(dir, relPath)
		if err != nil {
			return nil, err
		}

		disk, exists, err := readIfExists(fullPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", relPath, err)
		}

		prevEntry, tracked := prev.Files[relPath]

		var state FileState
		switch {
		case !exists && !pf.Managed && tracked:
			// Repository-owned starter/overlay was intentionally deleted by the user.
			state = StatusOK
		case !exists:
			state = StatusMissing
		case !pf.Managed:
			// Unmanaged overlays (e.g. AGENTS.md, CLAUDE.md, GEMINI.md, starter templates)
			// are owned by the repository.
			state = StatusOK
		case sameContent(disk, pf.Content):
			state = StatusOK
		case tracked && prevEntry.Managed && contentHash(disk) == prevEntry.SHA256:
			// Disk file matches what qakit last wrote, but embedded assets changed.
			state = StatusOutdated
		default:
			state = StatusModified
		}

		entries = append(entries, driftEntry{
			RelPath:     relPath,
			State:       state,
			Managed:     pf.Managed,
			Exists:      exists,
			SameContent: exists && sameContent(disk, pf.Content),
			Tracked:     tracked,
			PrevSHA:     prevEntry.SHA256,
			Planned:     pf.Content,
			Disk:        disk,
		})
	}
	return entries, nil
}

// orphanPaths lists manifest-tracked paths no longer produced by the current
// preset/modules/adapters, sorted for stable output.
func orphanPaths(prev manifest.Manifest, planned map[string]bool) []string {
	orphans := make([]string, 0)
	for relPath := range prev.Files {
		if !planned[relPath] {
			orphans = append(orphans, relPath)
		}
	}
	sort.Strings(orphans)
	return orphans
}
