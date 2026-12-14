package engine

import (
	"fmt"
	"io"

	"github.com/marekbrtkwcz/qakit/internal/engine/audit"
)

// Re-export the silent-skip & expiring-waiver audit API through the thin
// engine facade so internal/cli and internal/mcp import only internal/engine.
type (
	AuditStatus          = audit.Status
	AuditRule            = audit.Rule
	AuditOptions         = audit.Options
	AuditWaiver          = audit.Waiver
	AuditFinding         = audit.Finding
	AuditResult          = audit.Result
	AuditRuleExplanation = audit.RuleExplanation
	PruneWaiversResult   = audit.PruneWaiversResult
)

const (
	AuditStatusUnwaived      = audit.StatusUnwaived
	AuditStatusInvalidWaiver = audit.StatusInvalidWaiver
	AuditStatusExpiredWaiver = audit.StatusExpiredWaiver
	AuditStatusWaived        = audit.StatusWaived
	AuditStatusOptIn         = audit.StatusOptIn

	AuditRuleSkipTest          = audit.RuleSkipTest
	AuditRuleSuppressLint      = audit.RuleSuppressLint
	AuditRuleSuppressType      = audit.RuleSuppressType
	AuditRuleCIContinueOnError = audit.RuleCIContinueOnError
)

// Audit scans opts.Dir for silent test skips, lint/type suppressions, and CI
// continue-on-error overrides, validating any adjacent `qakit-waiver:` comment.
func Audit(opts AuditOptions) (AuditResult, error) {
	return audit.Run(opts)
}

// PruneExpiredWaivers removes expired `qakit-waiver:` comments from the tree
// under dir (standalone comment lines only; trailing waivers on code lines are
// reported in Inline and left untouched). With dryRun nothing is written.
func PruneExpiredWaivers(dir string, exclude []string, dryRun bool) (PruneWaiversResult, error) {
	return audit.PruneExpiredWaivers(dir, exclude, dryRun)
}

// ExplainAuditRule returns remediation guidance and examples for a single audit rule.
func ExplainAuditRule(rule string) (AuditRuleExplanation, error) {
	return audit.ExplainRule(rule)
}

// ExplainAllAuditRules returns explanations for every audit rule in canonical order.
func ExplainAllAuditRules() []AuditRuleExplanation {
	return audit.ExplainAllRules()
}

// AuditBaselineFileName is the default audit baseline file in the scanned dir.
const AuditBaselineFileName = audit.BaselineFileName

// WriteAuditBaseline accepts every failing finding of res as existing debt and
// writes the baseline to path (relative paths resolve against dir). It returns
// the written path and the number of accepted findings.
func WriteAuditBaseline(dir, path string, res AuditResult) (string, int, error) {
	defer lockDir(dir)()
	target := audit.ResolveBaselinePath(dir, path)
	b := audit.NewBaseline(res)
	n := 0
	for _, e := range b.Entries {
		n += e.Count
	}
	return target, n, audit.WriteBaseline(target, b)
}

// PruneAuditBaseline rewrites an existing baseline with only the entries that
// still match current findings (removing paid-off debt without accepting any
// new findings). It returns the written path, remaining count, and pruned count.
func PruneAuditBaseline(dir, path string, res AuditResult) (string, int, int, error) {
	defer lockDir(dir)()
	target := res.Baseline
	if target == "" {
		target = audit.ResolveBaselinePath(dir, path)
		return "", 0, 0, fmt.Errorf("audit baseline %s does not exist (create it with --write-baseline)", target)
	}
	b := audit.PruneBaseline(res)
	remaining := 0
	for _, e := range b.Entries {
		remaining += e.Count
	}
	return target, remaining, res.StaleBaseline, audit.WriteBaseline(target, b)
}

// WriteAuditSARIF renders an audit as SARIF 2.1.0 for code scanning.
func WriteAuditSARIF(w io.Writer, res AuditResult, toolVersion string) error {
	return audit.WriteSARIF(w, res, toolVersion)
}
