package engine

import (
	"fmt"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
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
	Dir       string       `json:"dir"`
	Preset    string       `json:"preset"`
	Modules   []string     `json:"modules,omitempty"`
	Adapters  []string     `json:"adapters"`
	DryRun    bool         `json:"dry_run"`
	Conflicts int          `json:"conflicts"`
	Warnings  []string     `json:"warnings,omitempty"`
	Files     []FileResult `json:"files"`
}

// Sync updates managed files using .qakit.json SHA-256 digests to protect
// locally modified files from silent overwrites, and removes unmodified orphans.
func Sync(opts SyncOptions) (SyncResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return SyncResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	if err := assertNotDowngrade(&prev, opts.QakitVersion, opts.Force); err != nil {
		return SyncResult{}, err
	}

	out, err := reconcile(reconcileInput{
		Dir:               opts.Dir,
		Preset:            prev.Preset,
		Modules:           prev.Modules,
		Adapters:          prev.Adapters,
		DryRun:            opts.DryRun,
		Force:             opts.Force,
		QakitVersion:      opts.QakitVersion,
		Prev:              &prev,
		QuietStarterDrift: true, // sync must not re-warn about ordinary edits to starter files
	})
	if err != nil {
		return SyncResult{}, err
	}

	return SyncResult{
		Dir:       opts.Dir,
		Preset:    prev.Preset,
		Modules:   out.Modules,
		Adapters:  out.Adapters,
		DryRun:    opts.DryRun,
		Conflicts: out.Conflicts,
		Warnings:  out.Warnings,
		Files:     out.Files,
	}, nil
}
