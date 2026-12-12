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
	Dir string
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
	Source         string       `json:"source,omitempty"`
	PreviousCommit string       `json:"previousCommit,omitempty"`
	Commit         string       `json:"commit,omitempty"`
	Changed        bool         `json:"changed"`
	Local          bool         `json:"local,omitempty"`
	Conflicts      int          `json:"conflicts"`
	Files          []FileResult `json:"files,omitempty"`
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
	if timeout == 0 {
		timeout = defaultOverlayGitTimeout
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return OverlayUpdateResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	overlay := strings.TrimSpace(prev.Overlay)
	if overlay == "" {
		return OverlayUpdateResult{}, fmt.Errorf("no overlay configured in %s; init one with 'qakit init --overlay <path-or-git>'", manifest.FileName)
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
		Source:         overlay,
		PreviousCommit: pinned,
	}

	if !isGitOverlaySource(overlay) {
		// A local overlay has no upstream commit: re-apply its current content.
		res.Local = true
		syncRes, err := syncLocked(SyncOptions{
			Dir:             opts.Dir,
			QakitVersion:    opts.QakitVersion,
			OverlayApprover: opts.OverlayApprover,
		})
		if err != nil {
			return OverlayUpdateResult{}, err
		}
		res.Conflicts = syncRes.Conflicts
		res.Files = syncRes.Files
		return res, nil
	}

	// refresh=true bypasses the cache: this is the explicit "check upstream" op
	// (nil approver = consent, the user asked for the update themselves).
	_, commit, cleanup, err := resolveOverlayDirPinned(opts.Dir, overlay, "", true, timeout, nil)
	if err != nil {
		return OverlayUpdateResult{}, err
	}
	defer cleanup()
	if commit == "" {
		return OverlayUpdateResult{}, fmt.Errorf("overlay %q: could not resolve a commit SHA", overlay)
	}
	res.Commit = commit
	res.Changed = commit != res.PreviousCommit

	// Reconcile against the freshly cached commit before pruning old cache
	// entries. reconcile enforces the downgrade guard, validates the new
	// overlay bundle, writes managed files, and only then updates
	// .qakit.overlay.lock and .qakit.json — so a bad upstream commit or
	// downgrade attempt never mutates the repo's pin.
	out, err := reconcile(reconcileInput{
		Dir:               opts.Dir,
		Preset:            prev.Preset,
		Overlay:           overlay,
		OverlayCommit:     commit,
		Modules:           prev.Modules,
		Adapters:          prev.Adapters,
		QakitVersion:      opts.QakitVersion,
		Prev:              &prev,
		OverlayApprover:   opts.OverlayApprover,
		QuietStarterDrift: true,
	})
	if err != nil {
		return OverlayUpdateResult{}, err
	}
	pruneOverlayCache(overlay, commit)

	res.Conflicts = out.Conflicts
	res.Files = out.Files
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
