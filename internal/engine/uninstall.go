package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/marekbrtkwcz/qakit/internal/lockfile"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// UninstallOptions configures removing qakit-managed files from a repository.
type UninstallOptions struct {
	Dir    string
	DryRun bool
	Force  bool
}

// UninstallResult summarizes the planned or applied uninstall actions.
type UninstallResult struct {
	Dir             string       `json:"dir"`
	Preset          string       `json:"preset"`
	DryRun          bool         `json:"dry_run"`
	Files           []FileResult `json:"files"`
	Conflicts       int          `json:"conflicts"`
	ManifestRemoved bool         `json:"manifestRemoved"`
}

// Uninstall removes qakit-managed files recorded in .qakit.json while
// preserving repository-owned local overlays (managed: false, such as AGENTS.md
// and starter templates) and locally edited managed files (unless Force is set).
// When all managed files are removed cleanly, .qakit.json and
// .qakit.overlay.lock are removed as well.
func Uninstall(opts UninstallOptions) (UninstallResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	defer lockDir(opts.Dir)()

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return UninstallResult{}, fmt.Errorf("load %s (repository is not initialized with qakit): %w", manifest.FileName, err)
	}

	paths := make([]string, 0, len(prev.Files))
	for relPath := range prev.Files {
		paths = append(paths, relPath)
	}
	sort.Strings(paths)

	results := make([]FileResult, 0, len(paths))
	var removals []string
	remaining := make(map[string]manifest.FileEntry, len(prev.Files))
	conflicts := 0

	for _, relPath := range paths {
		entry := prev.Files[relPath]
		if !entry.Managed {
			results = append(results, FileResult{Path: relPath, Action: ActionSkipUnmanaged, Managed: false})
			remaining[relPath] = entry
			continue
		}

		fullPath, err := safeJoin(opts.Dir, relPath)
		if err != nil {
			return UninstallResult{}, err
		}
		disk, readErr := os.ReadFile(fullPath)
		if errors.Is(readErr, os.ErrNotExist) {
			results = append(results, FileResult{Path: relPath, Action: ActionUntrack, Managed: true})
			continue
		}
		if readErr != nil {
			return UninstallResult{}, fmt.Errorf("read %s: %w", relPath, readErr)
		}

		if contentHash(disk) == entry.SHA256 || opts.Force {
			results = append(results, FileResult{Path: relPath, Action: ActionRemove, Managed: true})
			removals = append(removals, fullPath)
			continue
		}

		results = append(results, FileResult{Path: relPath, Action: ActionConflictSkip, Managed: true})
		remaining[relPath] = entry
		conflicts++
	}

	manifestRemoved := false
	if !opts.DryRun {
		for _, fullPath := range removals {
			if err := os.Remove(fullPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return UninstallResult{}, fmt.Errorf("remove %s: %w", fullPath, err)
			}
			pruneEmptyDirs(opts.Dir, filepath.Dir(fullPath))
		}
		if conflicts == 0 {
			if err := os.Remove(filepath.Join(opts.Dir, manifest.FileName)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return UninstallResult{}, fmt.Errorf("remove %s: %w", manifest.FileName, err)
			}
			if err := os.Remove(lockfile.Path(opts.Dir)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return UninstallResult{}, fmt.Errorf("remove %s: %w", lockfile.FileName, err)
			}
			manifestRemoved = true
		} else {
			prev.Files = remaining
			if err := manifest.Save(opts.Dir, prev); err != nil {
				return UninstallResult{}, err
			}
		}
	}

	return UninstallResult{
		Dir:             opts.Dir,
		Preset:          prev.Preset,
		DryRun:          opts.DryRun,
		Files:           results,
		Conflicts:       conflicts,
		ManifestRemoved: manifestRemoved,
	}, nil
}
