package engine

import "github.com/marekbrtkwcz/qakit/internal/engine/audit"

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
