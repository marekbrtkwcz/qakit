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

// FileState describes the drift state of a single file relative to .qakit.json
// and the current embedded qakit assets.
type FileState string

const (
	StatusOK       FileState = "ok"
	StatusModified FileState = "modified"
	StatusMissing  FileState = "missing"
	StatusOutdated FileState = "outdated"
)

// StatusFile records the drift state for a single tracked path.
type StatusFile struct {
	Path    string
	State   FileState
	Managed bool
}

// StatusOptions configures the read-only status check.
type StatusOptions struct {
	Dir string
}

// StatusResult summarizes drift across all files expected by .qakit.json.
type StatusResult struct {
	Dir          string
	Preset       string
	Modules      []string
	Adapters     []string
	QakitVersion string
	Files        []StatusFile
	OK           int
	Modified     int
	Missing      int
	Outdated     int
}

// HasDrift reports whether any expected file is modified, outdated, or missing.
func (r StatusResult) HasDrift() bool {
	return r.Modified > 0 || r.Missing > 0 || r.Outdated > 0
}

// Status inspects the target directory against .qakit.json and current embedded
// assets without modifying any files on disk.
func Status(opts StatusOptions) (StatusResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return StatusResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	adapterNames, normalizedModules, paths, byPath, err := renderPlannedFiles(prev.Preset, prev.Modules, prev.Adapters)
	if err != nil {
		return StatusResult{}, err
	}

	res := StatusResult{
		Dir:          opts.Dir,
		Preset:       prev.Preset,
		Modules:      normalizedModules,
		Adapters:     adapterNames,
		QakitVersion: prev.QakitVersion,
		Files:        make([]StatusFile, 0, len(paths)),
	}

	for _, relPath := range paths {
		pf := byPath[relPath]
		fullPath := filepath.Join(opts.Dir, filepath.FromSlash(relPath))

		diskBytes, readErr := os.ReadFile(fullPath)
		exists := readErr == nil
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			return StatusResult{}, fmt.Errorf("read %s: %w", relPath, readErr)
		}

		prevEntry, tracked := prev.Files[relPath]
		var state FileState

		switch {
		case !exists:
			state = StatusMissing
			res.Missing++
		case !pf.Managed:
			// Unmanaged overlays (e.g. AGENTS.md) are owned by the repository.
			state = StatusOK
			res.OK++
		case bytes.Equal(diskBytes, pf.Content):
			state = StatusOK
			res.OK++
		case tracked && manifest.SHA256Hex(diskBytes) == prevEntry.SHA256:
			// Disk file matches what qakit last wrote, but embedded assets changed.
			state = StatusOutdated
			res.Outdated++
		default:
			// Managed file differs from both current assets and manifest digest.
			state = StatusModified
			res.Modified++
		}

		res.Files = append(res.Files, StatusFile{
			Path:    relPath,
			State:   state,
			Managed: pf.Managed,
		})
	}

	return res, nil
}

// renderPlannedFiles loads the preset and module bundle, resolves adapters,
// renders all files, deduplicates shared paths, and returns sorted target paths.
func renderPlannedFiles(preset string, requestedModules []string, requestedAdapters []string) ([]string, []string, []string, map[string]adapter.PlannedFile, error) {
	bundle, err := assets.LoadBundle(preset, requestedModules...)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	adapters, err := adapter.Resolve(requestedAdapters)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	byPath := map[string]adapter.PlannedFile{}
	adapterNames := make([]string, 0, len(adapters))
	for _, a := range adapters {
		adapterNames = append(adapterNames, a.Name())
		rendered, err := a.Render(bundle)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("render adapter %s: %w", a.Name(), err)
		}
		for _, f := range rendered {
			key := filepath.ToSlash(f.Path)
			if existing, ok := byPath[key]; ok {
				if !bytes.Equal(existing.Content, f.Content) {
					return nil, nil, nil, nil, fmt.Errorf("conflicting content for %s between adapters", key)
				}
				continue
			}
			f.Path = key
			byPath[key] = f
		}
	}

	for _, tf := range bundle.Files {
		key := filepath.ToSlash(tf.Path)
		pf := adapter.PlannedFile{
			Path:    key,
			Content: tf.Content,
			Managed: tf.Managed,
		}
		if existing, ok := byPath[key]; ok {
			if !bytes.Equal(existing.Content, pf.Content) {
				return nil, nil, nil, nil, fmt.Errorf("conflicting content for %s between template and adapter", key)
			}
			continue
		}
		byPath[key] = pf
	}

	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	return adapterNames, bundle.Modules, paths, byPath, nil
}
