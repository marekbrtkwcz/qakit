package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

const (
	ActionUpdate       Action = "update"
	ActionConflictSkip Action = "conflict-skip"
)

// SyncOptions configures the sync workflow.
type SyncOptions struct {
	Dir          string
	DryRun       bool
	Force        bool
	QakitVersion string
}

// SyncResult summarizes what sync planned or applied.
type SyncResult struct {
	Dir       string
	Preset    string
	Adapters  []string
	DryRun    bool
	Conflicts int
	Files     []FileResult
}

// Sync updates managed files using .qakit.json SHA-256 digests to protect
// locally modified files from silent overwrites.
func Sync(opts SyncOptions) (SyncResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	if opts.QakitVersion == "" {
		opts.QakitVersion = "0.1.0"
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return SyncResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	bundle, err := assets.LoadBundle(prev.Preset)
	if err != nil {
		return SyncResult{}, err
	}

	adapters, err := adapter.Resolve(prev.Adapters)
	if err != nil {
		return SyncResult{}, err
	}

	byPath := map[string]adapter.PlannedFile{}
	adapterNames := make([]string, 0, len(adapters))
	for _, a := range adapters {
		adapterNames = append(adapterNames, a.Name())
		rendered, err := a.Render(bundle)
		if err != nil {
			return SyncResult{}, fmt.Errorf("render adapter %s: %w", a.Name(), err)
		}
		for _, f := range rendered {
			key := filepath.ToSlash(f.Path)
			if existing, ok := byPath[key]; ok {
				if !bytes.Equal(existing.Content, f.Content) {
					return SyncResult{}, fmt.Errorf("conflicting content for %s between adapters", key)
				}
				continue
			}
			f.Path = key
			byPath[key] = f
		}
	}

	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	next := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  opts.QakitVersion,
		Preset:        prev.Preset,
		Adapters:      adapterNames,
		Files:         map[string]manifest.FileEntry{},
	}

	results := make([]FileResult, 0, len(paths))
	conflicts := 0

	for _, relPath := range paths {
		pf := byPath[relPath]
		fullPath := filepath.Join(opts.Dir, filepath.FromSlash(relPath))

		diskBytes, readErr := os.ReadFile(fullPath)
		exists := readErr == nil
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			return SyncResult{}, fmt.Errorf("read %s: %w", relPath, readErr)
		}

		prevEntry, tracked := prev.Files[relPath]
		var action Action
		var finalBytes []byte

		switch {
		case !exists:
			action = ActionCreate
			finalBytes = pf.Content
		case bytes.Equal(diskBytes, pf.Content):
			action = ActionUnchanged
			finalBytes = diskBytes
		case !pf.Managed:
			action = ActionSkipUnmanaged
			finalBytes = diskBytes
		case tracked && manifest.SHA256Hex(diskBytes) == prevEntry.SHA256:
			// Disk file matches what qakit last wrote; safe to update cleanly.
			action = ActionUpdate
			finalBytes = pf.Content
		case opts.Force:
			action = ActionOverwrite
			finalBytes = pf.Content
		default:
			// File was locally modified relative to the manifest digest.
			action = ActionConflictSkip
			finalBytes = diskBytes
			conflicts++
		}

		if !opts.DryRun && (action == ActionCreate || action == ActionUpdate || action == ActionOverwrite) {
			if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
				return SyncResult{}, fmt.Errorf("mkdir for %s: %w", relPath, err)
			}
			if err := os.WriteFile(fullPath, pf.Content, 0o644); err != nil {
				return SyncResult{}, fmt.Errorf("write %s: %w", relPath, err)
			}
		}

		// Preserve previous manifest digest on conflict-skip so future syncs still detect drift.
		recordedSHA := manifest.SHA256Hex(finalBytes)
		if action == ActionConflictSkip && tracked {
			recordedSHA = prevEntry.SHA256
		}
		next.Files[relPath] = manifest.FileEntry{
			SHA256:  recordedSHA,
			Managed: pf.Managed,
		}

		results = append(results, FileResult{
			Path:    relPath,
			Action:  action,
			Managed: pf.Managed,
		})
	}

	if !opts.DryRun {
		if err := manifest.Save(opts.Dir, next); err != nil {
			return SyncResult{}, err
		}
	}

	return SyncResult{
		Dir:       opts.Dir,
		Preset:    prev.Preset,
		Adapters:  adapterNames,
		DryRun:    opts.DryRun,
		Conflicts: conflicts,
		Files:     results,
	}, nil
}
