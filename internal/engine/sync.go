package engine

import (
	"fmt"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// SyncOptions configures the sync workflow.
type SyncOptions struct {
	Dir          string
	DryRun       bool
	Force        bool
	QakitVersion string
	// OverlayApprover approves fetching the overlay source from .qakit.json.
	OverlayApprover OverlayApprover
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
	defer lockDir(opts.Dir)()
	return syncLocked(opts)
}

// syncLocked is Sync without the per-directory mutex, for callers that already
// hold it (OverlayUpdate) — a plain sync.Mutex is not re-entrant.
func syncLocked(opts SyncOptions) (SyncResult, error) {
	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return SyncResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	// The downgrade guard runs inside reconcile, which every command shares.

	var pinned string
	if strings.TrimSpace(prev.Overlay) != "" {
		var perr error
		pinned, perr = pinnedOverlayCommit(opts.Dir, &prev)
		if perr != nil {
			return SyncResult{}, perr
		}
	}

	out, err := reconcile(reconcileInput{
		Dir:          opts.Dir,
		Preset:       prev.Preset,
		Overlay:      prev.Overlay,
		Modules:      prev.Modules,
		Adapters:     prev.Adapters,
		DryRun:       opts.DryRun,
		Force:        opts.Force,
		QakitVersion: opts.QakitVersion,
		Prev:         &prev,

		OverlayApprover:   opts.OverlayApprover,
		OverlayCommit:     pinned,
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
