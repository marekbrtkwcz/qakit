package engine

import (
	"io"

	"github.com/marekbrtkwcz/qakit/internal/engine/audit"
)

// Re-export the silent-skip & expiring-waiver audit API through the thin
// engine facade so internal/cli and internal/mcp import only internal/engine.
type (
	AuditStatus  = audit.Status
	AuditRule    = audit.Rule
	AuditOptions = audit.Options
	AuditWaiver  = audit.Waiver
	AuditFinding = audit.Finding
	AuditResult  = audit.Result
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

// AuditBaselineFileName is the default audit baseline file in the scanned dir.
const AuditBaselineFileName = audit.BaselineFileName

// WriteAuditBaseline accepts every failing finding of res as existing debt and
// writes the baseline to path (relative paths resolve against dir). It returns
// the written path and the number of accepted findings.
func WriteAuditBaseline(dir, path string, res AuditResult) (string, int, error) {
	target := audit.ResolveBaselinePath(dir, path)
	b := audit.NewBaseline(res)
	n := 0
	for _, e := range b.Entries {
		n += e.Count
	}
	return target, n, audit.WriteBaseline(target, b)
}

// WriteAuditSARIF renders an audit as SARIF 2.1.0 for code scanning.
func WriteAuditSARIF(w io.Writer, res AuditResult, toolVersion string) error {
	return audit.WriteSARIF(w, res, toolVersion)
}
