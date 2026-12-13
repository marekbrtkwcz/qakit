package engine

import (
	"fmt"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/lockfile"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// OverlayUpdateOptions configures the explicit overlay pin update.
type OverlayUpdateOptions struct {
	Dir    string
	DryRun bool
	Force  bool
	// QakitVersion is recorded in .qakit.json when it changes.
	QakitVersion string
	// OverlayApprover approves fetching the overlay source before cloning.
	OverlayApprover OverlayApprover
	// Timeout bounds the git fetch; zero uses the default.
	Timeout time.Duration
}

// OverlayUpdateResult summarizes the pin move and the applied file changes.
type OverlayUpdateResult struct {
	Dir            string       `json:"dir"`
	DryRun         bool         `json:"dry_run,omitempty"`
	Source         string       `json:"source,omitempty"`
	PreviousCommit string       `json:"previousCommit,omitempty"`
	Commit         string       `json:"commit,omitempty"`
	Changed        bool         `json:"changed"`
	Local          bool         `json:"local,omitempty"`
	Conflicts      int          `json:"conflicts"`
	Files          []FileResult `json:"files,omitempty"`
	Warnings       []string     `json:"warnings,omitempty"`
}

// OverlayUpdate fetches the current upstream commit of the overlay recorded in
// .qakit.json, moves the pin in .qakit.overlay.lock (and the overlay_commit
// fallback in .qakit.json), prunes stale cached clones, and re-syncs managed
// files to the new overlay content. This is the only operation that moves the
// pin; status/diff/sync/hooks stay on the locked commit and work offline.
func OverlayUpdate(opts OverlayUpdateOptions) (OverlayUpdateResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	defer lockDir(opts.Dir)()
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultOverlayGitTimeout
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return OverlayUpdateResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	overlay := strings.TrimSpace(prev.Overlay)
	if overlay == "" {
		return OverlayUpdateResult{}, fmt.Errorf("%w in %s; init one with 'qakit init --overlay <path-or-git>'", ErrNoOverlayConfigured, manifest.FileName)
	}
	if err := assertNotDowngrade(&prev, opts.QakitVersion, opts.Force); err != nil {
		return OverlayUpdateResult{}, err
	}
	if opts.OverlayApprover != nil && !opts.OverlayApprover(overlay) {
		return OverlayUpdateResult{}, fmt.Errorf("overlay source %q was not approved; refusing to fetch it", overlay)
	}

	pinned, perr := pinnedOverlayCommit(opts.Dir, &prev)
	if perr != nil {
		return OverlayUpdateResult{}, perr
	}

	res := OverlayUpdateResult{
		Dir:            opts.Dir,
		DryRun:         opts.DryRun,
		Source:         overlay,
		PreviousCommit: pinned,
	}

	if !isGitOverlaySource(overlay) {
		// A local overlay has no upstream commit: re-apply its current content.
		res.Local = true
		syncRes, err := syncLocked(SyncOptions{
			Dir:             opts.Dir,
			DryRun:          opts.DryRun,
			Force:           opts.Force,
			QakitVersion:    opts.QakitVersion,
			OverlayApprover: opts.OverlayApprover,
		})
		if err != nil {
			return OverlayUpdateResult{}, err
		}
		res.Conflicts = syncRes.Conflicts
		res.Files = syncRes.Files
		res.Warnings = syncRes.Warnings
		return res, nil
	}

	// refresh=true bypasses the cache: this is the explicit "check upstream" op
	// (nil approver = consent, already checked above).
	overlayDir, commit, cleanup, err := resolveOverlayDirPinned(opts.Dir, overlay, "", true, timeout, nil)
	if err != nil {
		return OverlayUpdateResult{}, err
	}
	defer cleanup()
	if commit == "" {
		return OverlayUpdateResult{}, fmt.Errorf("overlay %q: could not resolve a commit SHA", overlay)
	}
	res.Commit = commit
	res.Changed = commit != res.PreviousCommit

	// Reconcile against the freshly resolved checkout before pruning old cache
	// entries. reconcile enforces the downgrade guard, validates the new
	// overlay bundle, writes managed files, and only then updates
	// .qakit.json and .qakit.overlay.lock — so a bad upstream commit or
	// downgrade attempt never mutates the repo's pin.
	out, err := reconcile(reconcileInput{
		Dir:                opts.Dir,
		Preset:             prev.Preset,
		Overlay:            overlay,
		OverlayCommit:      commit,
		ResolvedOverlayDir: overlayDir,
		Modules:            prev.Modules,
		Adapters:           prev.Adapters,
		DryRun:             opts.DryRun,
		Force:              opts.Force,
		QakitVersion:       opts.QakitVersion,
		Prev:               &prev,
		QuietStarterDrift:  true,
	})
	if err != nil {
		return OverlayUpdateResult{}, err
	}
	if !opts.DryRun {
		pruneOverlayCache(overlay, commit)
	}

	res.Conflicts = out.Conflicts
	res.Files = out.Files
	res.Warnings = out.Warnings
	return res, nil
}

// LockedOverlayCommit returns the commit pinned in the lockfile ("" when none).
// It is exported for MCP/CLI read-only reporting.
func LockedOverlayCommit(dir string) string {
	lf, err := lockfile.Load(dir)
	if err != nil {
		return ""
	}
	return lf.Commit()
}
