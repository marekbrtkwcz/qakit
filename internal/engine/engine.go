package engine

import (
	"errors"
	"fmt"
	"os"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// Action describes what an engine operation will do (or did) for a single target path.
type Action string

const (
	ActionCreate        Action = "create"
	ActionOverwrite     Action = "overwrite"
	ActionUnchanged     Action = "unchanged"
	ActionSkipExists    Action = "skip-exists"
	ActionSkipUnmanaged Action = "skip-unmanaged"
	ActionUpdate        Action = "update"
	ActionConflictSkip  Action = "conflict-skip"
	ActionRemove        Action = "remove"
	ActionUntrack       Action = "untrack"
)

// FileResult records the planned or executed action for one file.
type FileResult struct {
	Path    string `json:"path"`
	Action  Action `json:"action"`
	Managed bool   `json:"managed"`
}

// InitOptions configures the init workflow.
type InitOptions struct {
	Dir      string
	Preset   string
	Adapters []string
	// Modules to attach. nil inherits modules from an existing .qakit.json;
	// a non-nil (possibly empty) slice replaces them explicitly.
	Modules      []string
	DryRun       bool
	Force        bool
	GoModule     string
	QakitVersion string
}

// InitResult summarizes what init planned or applied.
type InitResult struct {
	Dir       string       `json:"dir"`
	Preset    string       `json:"preset"`
	Modules   []string     `json:"modules,omitempty"`
	Adapters  []string     `json:"adapters"`
	DryRun    bool         `json:"dryRun"`
	Conflicts int          `json:"conflicts"`
	Warnings  []string     `json:"warnings,omitempty"`
	Files     []FileResult `json:"files"`
}

// Init renders the selected preset, modules, and adapters, writes files (unless DryRun),
// and records SHA-256 digests in .qakit.json. Re-running init on an initialized repository
// preserves attached modules and cleans up files orphaned by adapter/preset changes.
func Init(opts InitOptions) (InitResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}

	prev, err := loadOptionalManifest(opts.Dir)
	if err != nil {
		return InitResult{}, err
	}

	modules := opts.Modules
	if modules == nil && prev != nil {
		modules = prev.Modules
	}

	out, err := reconcile(reconcileInput{
		Dir:          opts.Dir,
		Preset:       opts.Preset,
		Modules:      modules,
		Adapters:     opts.Adapters,
		DryRun:       opts.DryRun,
		Force:        opts.Force,
		GoModule:     opts.GoModule,
		QakitVersion: opts.QakitVersion,
		Prev:         prev,
	})
	if err != nil {
		return InitResult{}, err
	}

	return InitResult{
		Dir:       opts.Dir,
		Preset:    opts.Preset,
		Modules:   out.Modules,
		Adapters:  out.Adapters,
		DryRun:    opts.DryRun,
		Conflicts: out.Conflicts,
		Warnings:  out.Warnings,
		Files:     out.Files,
	}, nil
}

// loadOptionalManifest returns nil (without error) when .qakit.json does not exist yet.
func loadOptionalManifest(dir string) (*manifest.Manifest, error) {
	m, err := manifest.Load(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("load %s: %w", manifest.FileName, err)
	}
	return &m, nil
}
