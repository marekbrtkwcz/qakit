package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// AddOptions configures attaching one or more modules to an existing repository.
type AddOptions struct {
	Dir          string
	Modules      []string
	DryRun       bool
	Force        bool
	QakitVersion string
}

// AddResult summarizes what add planned or applied.
type AddResult struct {
	Dir          string
	Preset       string
	Modules      []string
	AddedModules []string
	Adapters     []string
	DryRun       bool
	Conflicts    int
	Files        []FileResult
}

// Add attaches one or more modules to an existing .qakit.json manifest,
// renders any new/updated files with deduplication, and preserves local edits.
func Add(opts AddOptions) (AddResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	if opts.QakitVersion == "" {
		opts.QakitVersion = "0.2.0"
	}

	requested := make([]string, 0, len(opts.Modules))
	for _, raw := range opts.Modules {
		if norm := assets.NormalizeModuleName(raw); norm != "" {
			requested = append(requested, norm)
		}
	}
	if len(requested) == 0 {
		return AddResult{}, fmt.Errorf("at least one module is required (available: %s)", strings.Join(assets.AvailableModules(), ", "))
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return AddResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	existingSet := map[string]bool{}
	for _, m := range prev.Modules {
		existingSet[assets.NormalizeModuleName(m)] = true
	}

	combined := make([]string, 0, len(prev.Modules)+len(requested))
	combined = append(combined, prev.Modules...)
	combined = append(combined, requested...)

	adapterNames, normalizedModules, paths, byPath, err := renderPlannedFiles(prev.Preset, combined, prev.Adapters)
	if err != nil {
		return AddResult{}, err
	}

	added := make([]string, 0, len(requested))
	for _, m := range normalizedModules {
		if !existingSet[m] {
			added = append(added, m)
		}
	}
	sort.Strings(added)

	next := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  opts.QakitVersion,
		Preset:        prev.Preset,
		Modules:       normalizedModules,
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
			return AddResult{}, fmt.Errorf("read %s: %w", relPath, readErr)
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
			action = ActionUpdate
			finalBytes = pf.Content
		case opts.Force:
			action = ActionOverwrite
			finalBytes = pf.Content
		default:
			action = ActionConflictSkip
			finalBytes = diskBytes
			conflicts++
		}

		if !opts.DryRun && (action == ActionCreate || action == ActionUpdate || action == ActionOverwrite) {
			if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
				return AddResult{}, fmt.Errorf("mkdir for %s: %w", relPath, err)
			}
			if err := os.WriteFile(fullPath, pf.Content, 0o644); err != nil {
				return AddResult{}, fmt.Errorf("write %s: %w", relPath, err)
			}
		}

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
			return AddResult{}, err
		}
	}

	return AddResult{
		Dir:          opts.Dir,
		Preset:       prev.Preset,
		Modules:      normalizedModules,
		AddedModules: added,
		Adapters:     adapterNames,
		DryRun:       opts.DryRun,
		Conflicts:    conflicts,
		Files:        results,
	}, nil
}
