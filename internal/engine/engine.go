package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// Action describes what Init will do (or did) for a single target path.
type Action string

const (
	ActionCreate        Action = "create"
	ActionOverwrite     Action = "overwrite"
	ActionUnchanged     Action = "unchanged"
	ActionSkipExists    Action = "skip-exists"
	ActionSkipUnmanaged Action = "skip-unmanaged"
)

// FileResult records the planned or executed action for one file.
type FileResult struct {
	Path    string
	Action  Action
	Managed bool
}

// InitOptions configures the init workflow.
type InitOptions struct {
	Dir          string
	Preset       string
	Modules      []string
	Adapters     []string
	DryRun       bool
	Force        bool
	QakitVersion string
}

// InitResult summarizes what init planned or applied.
type InitResult struct {
	Dir      string
	Preset   string
	Modules  []string
	Adapters []string
	DryRun   bool
	Files    []FileResult
}

// Init renders the selected preset and adapters, writes files (unless DryRun),
// and records SHA-256 digests in .qakit.json.
func Init(opts InitOptions) (InitResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	if opts.QakitVersion == "" {
		opts.QakitVersion = "0.1.0"
	}

	adapterNames, normalizedModules, paths, byPath, err := renderPlannedFiles(opts.Preset, opts.Modules, opts.Adapters)
	if err != nil {
		return InitResult{}, err
	}

	m := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  opts.QakitVersion,
		Preset:        opts.Preset,
		Modules:       normalizedModules,
		Adapters:      adapterNames,
		Files:         map[string]manifest.FileEntry{},
	}

	results := make([]FileResult, 0, len(paths))
	for _, relPath := range paths {
		pf := byPath[relPath]
		fullPath := filepath.Join(opts.Dir, filepath.FromSlash(relPath))

		existingBytes, readErr := os.ReadFile(fullPath)
		exists := readErr == nil
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			return InitResult{}, fmt.Errorf("read %s: %w", relPath, readErr)
		}

		var action Action
		var finalBytes []byte

		switch {
		case !exists:
			action = ActionCreate
			finalBytes = pf.Content
		case bytes.Equal(existingBytes, pf.Content):
			action = ActionUnchanged
			finalBytes = existingBytes
		case !pf.Managed:
			action = ActionSkipUnmanaged
			finalBytes = existingBytes
		case opts.Force:
			action = ActionOverwrite
			finalBytes = pf.Content
		default:
			action = ActionSkipExists
			finalBytes = existingBytes
		}

		if !opts.DryRun && (action == ActionCreate || action == ActionOverwrite) {
			if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
				return InitResult{}, fmt.Errorf("mkdir for %s: %w", relPath, err)
			}
			if err := os.WriteFile(fullPath, pf.Content, 0o644); err != nil {
				return InitResult{}, fmt.Errorf("write %s: %w", relPath, err)
			}
		}

		m.Files[relPath] = manifest.FileEntry{
			SHA256:  manifest.SHA256Hex(finalBytes),
			Managed: pf.Managed,
		}
		results = append(results, FileResult{
			Path:    relPath,
			Action:  action,
			Managed: pf.Managed,
		})
	}

	if !opts.DryRun {
		if err := os.MkdirAll(opts.Dir, 0o755); err != nil {
			return InitResult{}, fmt.Errorf("mkdir target dir: %w", err)
		}
		if err := manifest.Save(opts.Dir, m); err != nil {
			return InitResult{}, err
		}
	}

	return InitResult{
		Dir:      opts.Dir,
		Preset:   opts.Preset,
		Modules:  normalizedModules,
		Adapters: adapterNames,
		DryRun:   opts.DryRun,
		Files:    results,
	}, nil
}
