package engine

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/engine/verify"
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

// Passed reports whether every workspace verify run passed. A workspace whose
// preset configures no gates is skipped rather than failed: `qakit verify` exits
// 0 for that case with a "nothing was verified" note (Result.Passed stays false
// on purpose so JSON consumers never read it as a success), and a monorepo root
// that only carries skills must not fail the run for every workspace below it.
func (r RecursiveVerifyResult) Passed() bool {
	for _, w := range r.Workspaces {
		if w.Err != "" || w.Verify.Cancelled || w.Verify.Aborted || w.Verify.Failed > 0 || len(w.Verify.ExpiredQuarantine) > 0 {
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

// WorkspaceSync is the per-workspace outcome of a recursive sync run.
type WorkspaceSync struct {
	Dir  string     `json:"dir"`
	Sync SyncResult `json:"sync"`
	Err  string     `json:"error,omitempty"`
}

// RecursiveSyncResult aggregates `qakit sync --recursive` across workspaces.
// Each workspace is synced with the preset/modules/adapters recorded in its own
// .qakit.json — recursive sync never imposes the root's configuration.
type RecursiveSyncResult struct {
	Root       string          `json:"root"`
	Workspaces []WorkspaceSync `json:"workspaces"`
}

// Conflicts returns the total number of conflict-skipped files across
// workspaces. Workspaces that failed are counted by Failed, not here.
func (r RecursiveSyncResult) Conflicts() int {
	n := 0
	for _, w := range r.Workspaces {
		if w.Err == "" {
			n += w.Sync.Conflicts
		}
	}
	return n
}

// Failed returns the number of workspaces whose sync returned an error.
func (r RecursiveSyncResult) Failed() int {
	n := 0
	for _, w := range r.Workspaces {
		if w.Err != "" {
			n++
		}
	}
	return n
}

// SyncRecursive runs Sync in the root and every workspace directory. Only
// DryRun, Force, QakitVersion, and OverlayApprover propagate from opts; each
// workspace keeps its own preset, modules, adapters, and overlay.
func SyncRecursive(opts SyncOptions) (RecursiveSyncResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return RecursiveSyncResult{}, fmt.Errorf("load root %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	dirs, err := ResolveWorkspaces(opts.Dir, prev.Workspaces)
	if err != nil {
		return RecursiveSyncResult{}, err
	}
	if len(dirs) == 0 {
		return RecursiveSyncResult{}, fmt.Errorf("no workspaces found under %s (add \"workspaces\" globs to %s or initialize a sub-repository)", opts.Dir, manifest.FileName)
	}

	res := RecursiveSyncResult{Root: opts.Dir, Workspaces: make([]WorkspaceSync, 0, len(dirs))}
	for _, ws := range dirs {
		wsOpts := opts
		wsOpts.Dir = ws
		sr, err := Sync(wsOpts)
		wsRes := WorkspaceSync{Dir: ws, Sync: sr}
		if err != nil {
			wsRes.Err = err.Error()
		}
		res.Workspaces = append(res.Workspaces, wsRes)
	}
	return res, nil
}

// WorkspaceInit is the per-workspace outcome of a recursive init run.
type WorkspaceInit struct {
	Dir         string     `json:"dir"`
	Initialized bool       `json:"initialized"`
	Skipped     string     `json:"skipped,omitempty"` // reason when not initialized
	Init        InitResult `json:"init,omitempty"`
	Err         string     `json:"error,omitempty"`
}

// RecursiveInitResult aggregates `qakit init --recursive` across workspace
// candidates. Only directories without .qakit.json are initialized; ones
// that already have a manifest are reported as skipped (use sync for them).
type RecursiveInitResult struct {
	Root       string          `json:"root"`
	Workspaces []WorkspaceInit `json:"workspaces"`
}

// Conflicts returns the total number of conflict-skipped files across
// initialized workspaces. Workspaces that failed are counted by Failed.
func (r RecursiveInitResult) Conflicts() int {
	n := 0
	for _, w := range r.Workspaces {
		if w.Err == "" {
			n += w.Init.Conflicts
		}
	}
	return n
}

// Failed returns the number of workspaces whose init returned an error.
func (r RecursiveInitResult) Failed() int {
	n := 0
	for _, w := range r.Workspaces {
		if w.Err != "" {
			n++
		}
	}
	return n
}

// InitRecursive initializes every workspace candidate under the root that does
// not yet have a .qakit.json. It requires explicit workspaces globs in the root
// manifest (auto-discovery is deliberately not offered for init). Preset,
// adapters, modules, and overlay come from opts and apply to every newly
// initialized workspace uniformly.
func InitRecursive(opts InitOptions) (RecursiveInitResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return RecursiveInitResult{}, fmt.Errorf("load root %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	candidates, err := ResolveWorkspaceCandidates(opts.Dir, prev.Workspaces)
	if err != nil {
		return RecursiveInitResult{}, err
	}
	if len(candidates) == 0 {
		return RecursiveInitResult{}, fmt.Errorf("no workspace directories match the \"workspaces\" globs in root %s", manifest.FileName)
	}

	res := RecursiveInitResult{Root: opts.Dir, Workspaces: make([]WorkspaceInit, 0, len(candidates))}
	for _, ws := range candidates {
		if hasManifest(ws) {
			res.Workspaces = append(res.Workspaces, WorkspaceInit{
				Dir:     ws,
				Skipped: "already initialized (use 'qakit sync' to update)",
			})
			continue
		}
		wsOpts := opts
		wsOpts.Dir = ws
		ir, err := Init(wsOpts)
		wsRes := WorkspaceInit{Dir: ws, Initialized: err == nil, Init: ir}
		if err != nil {
			wsRes.Err = err.Error()
		}
		res.Workspaces = append(res.Workspaces, wsRes)
	}
	return res, nil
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

	// `--changed` in recursive mode resolves the change set once at the root
	// and selects whole workspaces. Every changed file belongs to its
	// DEEPEST workspace (the root owns files no workspace covers), and a
	// workspace runs when it owns a changed file or when one of its
	// inheritance-chain manifests does — so a change in the monorepo root
	// reaches every workspace that extends the root, while a change inside
	// one workspace never wakes another.
	var changedOwners []string
	if opts.ChangedBase != "" {
		rel, cerr := verify.ChangedFilesIn(opts.Dir, opts.ChangedBase)
		if cerr != nil {
			return RecursiveVerifyResult{}, cerr
		}
		for _, f := range rel {
			abs := filepath.Join(opts.Dir, filepath.FromSlash(f))
			changedOwners = append(changedOwners, deepestWorkspace(dirs, abs))
		}
	}

	for _, ws := range dirs {
		wsOpts := opts
		wsOpts.Dir = ws
		if opts.ChangedBase != "" && !verifyChangedTouched(ws, changedOwners) {
			res.Workspaces = append(res.Workspaces, WorkspaceVerify{Dir: ws, Verify: verify.Result{
				Dir:     ws,
				Skipped: true,
				Note: fmt.Sprintf("skipped by --changed %s: no changed file in this workspace or its inheritance chain",
					opts.ChangedBase),
			}})
			continue
		}
		vr, err := Verify(wsOpts)
		wsRes := WorkspaceVerify{Dir: ws, Verify: vr}
		if err != nil {
			wsRes.Err = err.Error()
		}
		res.Workspaces = append(res.Workspaces, wsRes)
	}
	return res, nil
}

// deepestWorkspace returns the workspace directory that owns an absolute
// changed file: the deepest one containing it, "" when none does.
func deepestWorkspace(dirs []string, file string) string {
	owner := ""
	for _, ws := range dirs {
		if isAbsPathInside(ws, file) && (owner == "" || len(ws) > len(owner)) {
			owner = ws
		}
	}
	return owner
}

// verifyChangedTouched reports whether a workspace must run under
// `verify --recursive --changed`: it owns a changed file, or a manifest
// directory on its "extends" chain owns one — so a change in the monorepo
// root reaches every workspace extending the root, but a change inside one
// workspace never wakes another. A broken inheritance chain counts as
// touched: the actual verify run then surfaces the load error instead of
// the workspace silently vanishing.
func verifyChangedTouched(ws string, owners []string) bool {
	for _, owner := range owners {
		if owner == ws {
			return true
		}
	}
	inh, err := manifest.ResolveInheritance(ws)
	if err != nil {
		return true
	}
	for _, owner := range owners {
		if owner == "" {
			continue
		}
		for _, d := range inh.Chain { // includes ws itself, already checked
			if d == owner {
				return true
			}
		}
	}
	return false
}

// isAbsPathInside reports whether file (an absolute path) lies strictly
// below dir on cleaned paths.
func isAbsPathInside(dir, file string) bool {
	d, err1 := filepath.Abs(dir)
	f, err2 := filepath.Abs(file)
	if err1 != nil || err2 != nil {
		return false
	}
	d, f = filepath.Clean(d), filepath.Clean(f)
	return strings.HasPrefix(f, d+string(filepath.Separator))
}

// WorkspaceDiff is the per-workspace outcome of a recursive diff run.
type WorkspaceDiff struct {
	Dir  string     `json:"dir"`
	Diff DiffResult `json:"diff"`
	Err  string     `json:"error,omitempty"`
}

// RecursiveDiffResult aggregates `qakit diff --recursive` across all workspaces
// of a monorepo root.
type RecursiveDiffResult struct {
	Root       string          `json:"root"`
	Workspaces []WorkspaceDiff `json:"workspaces"`
}

// HasDrift reports whether any workspace has drifted files or failed to load.
func (r RecursiveDiffResult) HasDrift() bool {
	for _, w := range r.Workspaces {
		if w.Err != "" || len(w.Diff.Entries) > 0 {
			return true
		}
	}
	return false
}

// DiffRecursive runs the read-only diff preview in the root and every workspace
// directory resolved from the root manifest's workspaces globs (or
// auto-discovered). Like `qakit diff`, it exits clean: the entries themselves
// are the report.
func DiffRecursive(opts DiffOptions) (RecursiveDiffResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	// No root lock: Diff takes the per-directory lock itself, and a
	// root==workspace dir would self-deadlock on the non-reentrant mutex.
	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return RecursiveDiffResult{}, fmt.Errorf("load root %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	dirs, err := ResolveWorkspaces(opts.Dir, prev.Workspaces)
	if err != nil {
		return RecursiveDiffResult{}, err
	}
	if len(dirs) == 0 {
		return RecursiveDiffResult{}, fmt.Errorf("no workspaces found under %s (add \"workspaces\" globs to %s or initialize a sub-repository)", opts.Dir, manifest.FileName)
	}

	res := RecursiveDiffResult{Root: opts.Dir, Workspaces: make([]WorkspaceDiff, 0, len(dirs))}
	for _, ws := range dirs {
		wsOpts := opts
		wsOpts.Dir = ws
		d, derr := Diff(wsOpts)
		wsRes := WorkspaceDiff{Dir: ws, Diff: d}
		if derr != nil {
			wsRes.Err = derr.Error()
		}
		res.Workspaces = append(res.Workspaces, wsRes)
	}
	return res, nil
}

// WorkspaceReport is the per-workspace outcome of a recursive report run.
type WorkspaceReport struct {
	Dir    string       `json:"dir"`
	Report ReportResult `json:"report"`
	Err    string       `json:"error,omitempty"`
}

// RecursiveReportResult aggregates `qakit report --recursive` across all
// workspaces of a monorepo root.
type RecursiveReportResult struct {
	Root       string            `json:"root"`
	Workspaces []WorkspaceReport `json:"workspaces"`
}

// ReportRecursive reads the local run history of the root and every workspace.
// A repository that never opted into recording reports Exists=false, which is a
// normal outcome rather than an error.
func ReportRecursive(opts ReportOptions) (RecursiveReportResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	// No root lock: Report is a pure file read.
	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return RecursiveReportResult{}, fmt.Errorf("load root %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	dirs, err := ResolveWorkspaces(opts.Dir, prev.Workspaces)
	if err != nil {
		return RecursiveReportResult{}, err
	}
	if len(dirs) == 0 {
		return RecursiveReportResult{}, fmt.Errorf("no workspaces found under %s (add \"workspaces\" globs to %s or initialize a sub-repository)", opts.Dir, manifest.FileName)
	}

	res := RecursiveReportResult{Root: opts.Dir, Workspaces: make([]WorkspaceReport, 0, len(dirs))}
	for _, ws := range dirs {
		wsOpts := opts
		wsOpts.Dir = ws
		r, rerr := Report(wsOpts)
		wsRes := WorkspaceReport{Dir: ws, Report: r}
		if rerr != nil {
			wsRes.Err = rerr.Error()
		}
		res.Workspaces = append(res.Workspaces, wsRes)
	}
	return res, nil
}
