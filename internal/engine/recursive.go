package engine

import (
	"fmt"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// WorkspaceStatus is the per-workspace outcome of a recursive status run.
type WorkspaceStatus struct {
	Dir    string       `json:"dir"`
	Status StatusResult `json:"status"`
	Err    string       `json:"error,omitempty"`
}

// RecursiveStatusResult aggregates `qakit status --recursive` across all
// workspaces of a monorepo root.
type RecursiveStatusResult struct {
	Root       string            `json:"root"`
	Workspaces []WorkspaceStatus `json:"workspaces"`
}

// HasDrift reports whether any workspace has drift or failed to load.
func (r RecursiveStatusResult) HasDrift() bool {
	for _, w := range r.Workspaces {
		if w.Err != "" || w.Status.HasDrift() {
			return true
		}
	}
	return false
}

// StatusRecursive runs Status in the root and every workspace directory
// resolved from the root manifest's workspaces globs (or auto-discovered).
func StatusRecursive(opts StatusOptions) (RecursiveStatusResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	// No root lock: each workspace takes its own per-directory lock inside
	// Status/Audit/Verify, and a root==workspace dir would self-deadlock on
	// the non-reentrant mutex.

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return RecursiveStatusResult{}, fmt.Errorf("load root %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	dirs, err := ResolveWorkspaces(opts.Dir, prev.Workspaces)
	if err != nil {
		return RecursiveStatusResult{}, err
	}
	if len(dirs) == 0 {
		return RecursiveStatusResult{}, fmt.Errorf("no workspaces found under %s (add \"workspaces\" globs to %s or initialize a sub-repository)", opts.Dir, manifest.FileName)
	}

	res := RecursiveStatusResult{Root: opts.Dir, Workspaces: make([]WorkspaceStatus, 0, len(dirs))}
	for _, ws := range dirs {
		wsOpts := opts
		wsOpts.Dir = ws
		st, err := Status(wsOpts)
		wsRes := WorkspaceStatus{Dir: ws, Status: st}
		if err != nil {
			wsRes.Err = err.Error()
		}
		res.Workspaces = append(res.Workspaces, wsRes)
	}
	return res, nil
}

// WorkspaceAudit is the per-workspace outcome of a recursive audit run.
type WorkspaceAudit struct {
	Dir   string      `json:"dir"`
	Audit AuditResult `json:"audit"`
	Err   string      `json:"error,omitempty"`
}

// RecursiveAuditResult aggregates `qakit audit --recursive` across workspaces.
type RecursiveAuditResult struct {
	Root       string           `json:"root"`
	Workspaces []WorkspaceAudit `json:"workspaces"`
}

// Passed reports whether every workspace audit passed.
func (r RecursiveAuditResult) Passed() bool {
	for _, w := range r.Workspaces {
		if w.Err != "" || !w.Audit.Passed {
			return false
		}
	}
	return len(r.Workspaces) > 0
}

// AuditRecursive runs Audit in the root and every workspace directory.
func AuditRecursive(opts AuditOptions) (RecursiveAuditResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	// No root lock: each workspace takes its own per-directory lock inside
	// Status/Audit/Verify, and a root==workspace dir would self-deadlock on
	// the non-reentrant mutex.

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return RecursiveAuditResult{}, fmt.Errorf("load root %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	dirs, err := ResolveWorkspaces(opts.Dir, prev.Workspaces)
	if err != nil {
		return RecursiveAuditResult{}, err
	}
	if len(dirs) == 0 {
		return RecursiveAuditResult{}, fmt.Errorf("no workspaces found under %s (add \"workspaces\" globs to %s or initialize a sub-repository)", opts.Dir, manifest.FileName)
	}

	res := RecursiveAuditResult{Root: opts.Dir, Workspaces: make([]WorkspaceAudit, 0, len(dirs))}
	for _, ws := range dirs {
		wsOpts := opts
		wsOpts.Dir = ws
		au, err := Audit(wsOpts)
		wsRes := WorkspaceAudit{Dir: ws, Audit: au}
		if err != nil {
			wsRes.Err = err.Error()
		}
		res.Workspaces = append(res.Workspaces, wsRes)
	}
	return res, nil
}

// WorkspaceVerify is the per-workspace outcome of a recursive verify run.
type WorkspaceVerify struct {
	Dir    string       `json:"dir"`
	Verify VerifyResult `json:"verify"`
	Err    string       `json:"error,omitempty"`
}

// RecursiveVerifyResult aggregates `qakit verify --recursive` across workspaces.
type RecursiveVerifyResult struct {
	Root       string            `json:"root"`
	Workspaces []WorkspaceVerify `json:"workspaces"`
}

// Passed reports whether every workspace verify run passed.
func (r RecursiveVerifyResult) Passed() bool {
	for _, w := range r.Workspaces {
		if w.Err != "" || !w.Verify.Passed {
			return false
		}
	}
	return len(r.Workspaces) > 0
}

// WorkspaceCheck is the per-workspace outcome of a recursive check run.
type WorkspaceCheck struct {
	Dir   string      `json:"dir"`
	Check CheckResult `json:"check"`
	Err   string      `json:"error,omitempty"`
}

// RecursiveCheckResult aggregates `qakit check --recursive` across workspaces.
type RecursiveCheckResult struct {
	Root       string           `json:"root"`
	Workspaces []WorkspaceCheck `json:"workspaces"`
}

// Passed reports whether every workspace check passed.
func (r RecursiveCheckResult) Passed() bool {
	for _, w := range r.Workspaces {
		if w.Err != "" || !w.Check.Passed {
			return false
		}
	}
	return len(r.Workspaces) > 0
}

// ExitCode returns the worst exit code across workspaces (0 when all passed).
func (r RecursiveCheckResult) ExitCode() int {
	code := 0
	for _, w := range r.Workspaces {
		if w.Err != "" {
			if code == 0 {
				code = 1
			}
			continue
		}
		if w.Check.ExitCode > code {
			code = w.Check.ExitCode
		}
	}
	return code
}

// CheckRecursive runs the full check pipeline (doctor + status + audit +
// verify) in the root and every workspace directory.
func CheckRecursive(opts CheckOptions) (RecursiveCheckResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return RecursiveCheckResult{}, fmt.Errorf("load root %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	dirs, err := ResolveWorkspaces(opts.Dir, prev.Workspaces)
	if err != nil {
		return RecursiveCheckResult{}, err
	}
	if len(dirs) == 0 {
		return RecursiveCheckResult{}, fmt.Errorf("no workspaces found under %s (add \"workspaces\" globs to %s or initialize a sub-repository)", opts.Dir, manifest.FileName)
	}

	res := RecursiveCheckResult{Root: opts.Dir, Workspaces: make([]WorkspaceCheck, 0, len(dirs))}
	for _, ws := range dirs {
		wsOpts := opts
		wsOpts.Dir = ws
		cr, err := Check(wsOpts)
		wsRes := WorkspaceCheck{Dir: ws, Check: cr}
		if err != nil {
			wsRes.Err = err.Error()
		}
		res.Workspaces = append(res.Workspaces, wsRes)
	}
	return res, nil
}

// VerifyRecursive runs Verify in the root and every workspace directory.
func VerifyRecursive(opts VerifyOptions) (RecursiveVerifyResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	// No root lock: each workspace takes its own per-directory lock inside
	// Status/Audit/Verify, and a root==workspace dir would self-deadlock on
	// the non-reentrant mutex.

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return RecursiveVerifyResult{}, fmt.Errorf("load root %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	dirs, err := ResolveWorkspaces(opts.Dir, prev.Workspaces)
	if err != nil {
		return RecursiveVerifyResult{}, err
	}
	if len(dirs) == 0 {
		return RecursiveVerifyResult{}, fmt.Errorf("no workspaces found under %s (add \"workspaces\" globs to %s or initialize a sub-repository)", opts.Dir, manifest.FileName)
	}

	res := RecursiveVerifyResult{Root: opts.Dir, Workspaces: make([]WorkspaceVerify, 0, len(dirs))}
	for _, ws := range dirs {
		wsOpts := opts
		wsOpts.Dir = ws
		vr, err := Verify(wsOpts)
		wsRes := WorkspaceVerify{Dir: ws, Verify: vr}
		if err != nil {
			wsRes.Err = err.Error()
		}
		res.Workspaces = append(res.Workspaces, wsRes)
	}
	return res, nil
}
