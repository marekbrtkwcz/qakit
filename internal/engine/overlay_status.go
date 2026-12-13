package engine

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/engine/overlay"
	"github.com/marekbrtkwcz/qakit/internal/lockfile"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// OverlayStatusOptions configures the read-only overlay status check.
type OverlayStatusOptions struct {
	Dir string
	// Check queries the remote upstream commit via read-only `git ls-remote`
	// to report whether the lockfile pin is outdated. When false, the check
	// stays 100% offline.
	Check bool
	// OverlayApprover approves querying the remote upstream when Check is true.
	OverlayApprover OverlayApprover
	// Timeout bounds the upstream git ls-remote query; zero uses the default.
	Timeout time.Duration
}

// OverlayStatusResult reports the current overlay pin state without modifying
// .qakit.overlay.lock, .qakit.json, or any repository files.
// ErrNoOverlayConfigured reports that .qakit.json declares no team overlay.
// The CLI surfaces it as an error; MCP returns a normal "configured: false"
// result, because asking about overlay state in a repo without one is routine.
var ErrNoOverlayConfigured = errors.New("no overlay configured")

type OverlayStatusResult struct {
	Dir             string `json:"dir"`
	Source          string `json:"source,omitempty"`
	Local           bool   `json:"local,omitempty"`
	PinnedCommit    string `json:"pinnedCommit,omitempty"`
	ResolvedAt      string `json:"resolvedAt,omitempty"`
	LockfilePresent bool   `json:"lockfilePresent"`
	CachePresent    bool   `json:"cachePresent,omitempty"`
	Checked         bool   `json:"checked,omitempty"`
	UpstreamCommit  string `json:"upstreamCommit,omitempty"`
	Outdated        bool   `json:"outdated,omitempty"`
}

// OverlayStatus inspects the configured overlay pin and optionally checks
// whether the upstream Git repository has a newer commit, without modifying
// any files or the lockfile.
func OverlayStatus(opts OverlayStatusOptions) (OverlayStatusResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	defer lockDir(opts.Dir)()

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return OverlayStatusResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	source := strings.TrimSpace(prev.Overlay)
	if source == "" {
		return OverlayStatusResult{}, fmt.Errorf("%w in %s; init one with 'qakit init --overlay <path-or-git>'", ErrNoOverlayConfigured, manifest.FileName)
	}

	pinned, err := pinnedOverlayCommit(opts.Dir, &prev)
	if err != nil {
		return OverlayStatusResult{}, err
	}

	res := OverlayStatusResult{
		Dir:          opts.Dir,
		Source:       source,
		PinnedCommit: pinned,
	}

	if !isGitOverlaySource(source) {
		res.Local = true
		return res, nil
	}

	if lf, lerr := lockfile.Load(opts.Dir); lerr == nil && lf.Overlay != nil && lf.Overlay.Source == source {
		res.LockfilePresent = true
		res.ResolvedAt = lf.Overlay.ResolvedAt
	}
	res.CachePresent = overlay.IsCached(source, pinned)

	if !opts.Check {
		return res, nil
	}
	if opts.OverlayApprover != nil && !opts.OverlayApprover(source) {
		return OverlayStatusResult{}, fmt.Errorf("overlay source %q was not approved; refusing to query upstream", source)
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultOverlayGitTimeout
	}
	upstream, err := overlay.RemoteHead(source, timeout)
	if err != nil {
		return OverlayStatusResult{}, err
	}
	res.Checked = true
	res.UpstreamCommit = upstream
	res.Outdated = upstream != pinned
	return res, nil
}
