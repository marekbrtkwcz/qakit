package audit

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// Status classifies one detected skip/suppression site.
type Status string

const (
	StatusUnwaived      Status = "unwaived"
	StatusInvalidWaiver Status = "invalid-waiver"
	StatusExpiredWaiver Status = "expired-waiver"
	StatusWaived        Status = "waived"
	// StatusOptIn marks a skip gated on configuration: a valid
	// `qakit-optin:` comment names the environment variables that enable the
	// test. It never fails the audit and is listed in Result.OptIns.
	StatusOptIn Status = "opt-in"
)

// Rule identifies the class of silent skip or quality-gate suppression.
type Rule string

const (
	RuleSkipTest          Rule = "skip-test"
	RuleSuppressLint      Rule = "suppress-lint"
	RuleSuppressType      Rule = "suppress-type"
	RuleCIContinueOnError Rule = "ci-continue-on-error"
	RuleTautologyAssert   Rule = "tautology-assert"
	RuleEmptyCatch        Rule = "empty-catch"
	RuleEmptyTest         Rule = "empty-test"
	RuleRunnerWeakening   Rule = "runner-weakening"
	RuleRatchetRegression Rule = "ratchet-regression"
	RuleHardSleep         Rule = "hard-sleep"
	RuleForcedAction      Rule = "forced-action"
	RuleFragileSelector   Rule = "fragile-selector"
	RuleDebugLeftover     Rule = "debug-leftover"
	RuleInsecureClient    Rule = "insecure-client"
	RuleHardcodedSecret   Rule = "hardcoded-secret"
	RuleProdURLInTest     Rule = "prod-url-in-test"
	RuleDuplicateTest     Rule = "duplicate-test"
	RuleMissingTimeout    Rule = "missing-timeout"
)

// Options configures a silent-skip and waiver audit.
type Options struct {
	Dir string
	// Exclude skips additional relative slash-separated paths or directory names.
	Exclude []string
	// Disable selectively turns off named audit rules (merged with audit.disable
	// in .qakit.json). ratchet-regression can never be disabled.
	Disable []string
	// Now overrides the current clock (UTC date) for deterministic expiry checks.
	// Zero uses time.Now().UTC().
	Now time.Time
	// BaselinePath overrides the baseline file (default: Dir/.qakit.audit-baseline.json,
	// applied only when it exists). Relative paths are resolved against Dir.
	BaselinePath string
	// IgnoreBaseline reports every finding, as if no baseline existed.
	IgnoreBaseline bool
	// Since limits the audit to lines changed since the given git ref
	// (e.g. "HEAD~3", a branch name, or a commit SHA). Empty scans everything.
	// Only findings on added/modified lines are reported; unchanged lines are
	// not re-reported even if they contain skips.
	Since string
	// Ratchet fails the audit if coverage thresholds (fail_under /
	// coverageThreshold), baseline debt, or active waivers regressed relative
	// to HEAD (or Since when set).
	Ratchet bool
	// ExpiringWithinDays reports active waivers expiring within this many days
	// (inclusive of today) as non-blocking warnings in Result.ExpiringWaivers.
	// Zero disables early-expiry warnings; negative values are an error.
	ExpiringWithinDays int
}

// Waiver holds the parsed metadata from a `qakit-waiver:` comment, or from a
// `qakit-optin:` comment when OptIn is set.
type Waiver struct {
	Owner   string `json:"owner,omitempty"`
	Expires string `json:"expires,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Error   string `json:"error,omitempty"`
	// OptIn marks a `qakit-optin: env=A,B reason="..."` comment: a skip that
	// only runs when the named environment variables configure the test.
	OptIn bool     `json:"optIn,omitempty"`
	Env   []string `json:"env,omitempty"`
}

// Finding represents one detected skip or suppression site in the repository.
type Finding struct {
	Path    string  `json:"path"`
	Line    int     `json:"line"`
	Rule    Rule    `json:"rule"`
	Status  Status  `json:"status"`
	Snippet string  `json:"snippet"`
	Waiver  *Waiver `json:"waiver,omitempty"`
}

// Result summarizes a full repository audit.
type Result struct {
	Dir          string    `json:"dir"`
	ScannedFiles int       `json:"scannedFiles"`
	Passed       bool      `json:"passed"`
	Unwaived     int       `json:"unwaived"`
	Invalid      int       `json:"invalid"`
	Expired      int       `json:"expired"`
	Waived       int       `json:"waived"`
	Findings     []Finding `json:"findings,omitempty"`
	Waivers      []Finding `json:"waivers,omitempty"`
	// OptedIn counts configuration-gated skips with a valid `qakit-optin:`
	// comment, listed in OptIns. They never fail the audit.
	OptedIn int       `json:"optedIn,omitempty"`
	OptIns  []Finding `json:"optIns,omitempty"`
	// Baseline is the baseline file that was applied ("" when none).
	Baseline string `json:"baseline,omitempty"`
	// Baselined counts findings accepted by the baseline; they do not fail
	// the audit and are listed in BaselinedFindings.
	Baselined         int       `json:"baselined,omitempty"`
	BaselinedFindings []Finding `json:"baselinedFindings,omitempty"`
	// StaleBaseline counts baseline entries that no longer match any finding:
	// debt already paid off. Re-writing the baseline shrinks it.
	StaleBaseline int `json:"staleBaseline,omitempty"`
	// ExpiringSoon counts active waivers expiring within Options.ExpiringWithinDays.
	// Early-expiry warnings never fail the audit (Passed stays true).
	ExpiringSoon    int       `json:"expiringSoon,omitempty"`
	ExpiringWaivers []Finding `json:"expiringWaivers,omitempty"`
	// DisabledRules lists audit rules selectively disabled via audit.disable.
	DisabledRules []string `json:"disabledRules,omitempty"`
}

// defaultSkipDirs are dependency, build, VCS, and AI-instruction directories
// that never contain project source/test skip findings.
var defaultSkipDirs = map[string]bool{
	".git":         true,
	".hg":          true,
	".svn":         true,
	".agents":      true,
	".claude":      true,
	".vibe":        true,
	".venv":        true,
	"venv":         true,
	"__pycache__":  true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"coverage":     true,
	".next":        true,
	".nuxt":        true,
	".cache":       true,
	"target":       true,
}

type rulePattern struct {
	rule Rule
	re   *regexp.Regexp
	// unless, when set, cancels a match of re on the same line.
	unless *regexp.Regexp
	// matchStrings matches against noCommentLine (comments stripped, string
	// literals intact) instead of codeLine — needed for locator string
	// arguments such as `page.locator("xpath=//div[3]")`.
	matchStrings bool
}

var (
	// jsSkipRule is the named JS skip/focus rule: referenced by name (not by
	// slice index) in the block scanner and the empty-test dedup below.
	jsSkipRule = rulePattern{
		// Direct skips/focus, vitest skipIf/runIf, and node:test / mocha
		// imperative skips (t.skip(), this.skip()).
		rule: RuleSkipTest,
		re: regexp.MustCompile(`\b(?:test|it|describe|suite)\.(?:skip|fixme|only|skipIf|runIf)\s*\(` +
			`|\bx(?:it|test|describe)\s*\(` +
			`|\b(?:t|this)\.skip\s*\(`),
	}
	jsRules = []rulePattern{
		jsSkipRule,
		// A node:test `skip:` option passed to test/it/describe/suite on the
		// same line. `{ skip: false }` runs the test; objects such as
		// `{ skip: 10 }` outside a test call (pagination) are not matched.
		{
			rule:   RuleSkipTest,
			re:     regexp.MustCompile(`\b(?:test|it|describe|suite)\s*\(.*[{,]\s*skip\s*:`),
			unless: regexp.MustCompile(`[{,]\s*skip\s*:\s*false\b`),
		},
		{rule: RuleSuppressLint, re: regexp.MustCompile(`(?://|/\*)\s*(?:eslint-disable(?:-next-line|-line)?|biome-ignore)\b`)},
		{rule: RuleSuppressType, re: regexp.MustCompile(`(?://|/\*)\s*@ts-(?:ignore|expect-error|nocheck)\b`)},
		{rule: RuleDebugLeftover, re: regexp.MustCompile(`\b(?:page|frame)\.pause\s*\(\s*\)|\bdebugger\s*(?:;|$)`)},
		// WebdriverIO hard sleep: driver.pause(ms)/browser.pause(ms) in any
		// JS/TS file (specs and Screen Objects alike).
		{rule: RuleHardSleep, re: regexp.MustCompile(`\b(?:driver|browser)\.pause\s*\(`)},
		// WebdriverIO XPath locator: $("//...") / $$("xpath=...") in any
		// JS/TS file — Screen Objects in src/ are banned from XPath too.
		{rule: RuleFragileSelector, re: regexp.MustCompile(`\$\$?\s*\(\s*['"\x60](?:xpath=|//)`), matchStrings: true},
		{rule: RuleInsecureClient, re: regexp.MustCompile(`\bignoreHTTPSErrors\s*:\s*true\b|\brejectUnauthorized\s*:\s*false\b`)},
	}
	goTestSkipRule = rulePattern{
		rule: RuleSkipTest, re: regexp.MustCompile(`\b(?:[tbf]|tb)\.Skip(?:f|Now)?\s*\(`),
	}
	goTestSleepRule = rulePattern{
		rule: RuleHardSleep, re: regexp.MustCompile(`\btime\.Sleep\s*\(`),
	}
	goLintRule = rulePattern{
		rule: RuleSuppressLint, re: regexp.MustCompile(`//\s*nolint(?::|$|\s)`),
	}
	goInsecureRule = rulePattern{
		rule: RuleInsecureClient, re: regexp.MustCompile(`\bInsecureSkipVerify\s*:\s*true\b`),
	}
	javaSkipRule = rulePattern{
		rule: RuleSkipTest,
		re:   regexp.MustCompile(`@(?:Disabled|Ignore)\b|\bAssumptions\.assume(?:True|False)\s*\(`),
	}
	javaRules = []rulePattern{
		javaSkipRule,
		{rule: RuleSuppressLint, re: regexp.MustCompile(`(?://|/\*)\s*(?:NOPMD|CHECKSTYLE:OFF|NOSONAR)\b`)},
		{rule: RuleDebugLeftover, re: regexp.MustCompile(`\bpage\.pause\s*\(\s*\)`)},
		{rule: RuleInsecureClient, re: regexp.MustCompile(`\brelaxedHTTPSValidation\s*\(\s*\)|\bsetIgnoreHTTPSErrors\s*\(\s*true\s*\)`)},
	}
	javaTestExtraRules = []rulePattern{
		{rule: RuleHardSleep, re: regexp.MustCompile(`\bThread\.sleep\s*\(|\bpage\.waitForTimeout\s*\(`)},
		{rule: RuleEmptyCatch, re: regexp.MustCompile(`\bcatch\s*\([^)]*\)\s*\{\s*\}`)},
		{rule: RuleFragileSelector, re: regexp.MustCompile(`\.(?:locator|findElement)\s*\(\s*"(?:xpath=|//)`), matchStrings: true},
		hardcodedSecretRule,
		prodURLInTestRule,
	}
	csharpSkipRule = rulePattern{
		rule: RuleSkipTest,
		re:   regexp.MustCompile(`\[\s*(?:Fact|Theory|Test)\s*\([^)]*\bSkip\s*=|\[\s*Ignore\b|\bAssert\.Ignore\s*\(`),
	}
	csharpRules = []rulePattern{
		csharpSkipRule,
		{rule: RuleSuppressLint, re: regexp.MustCompile(`(?://|/\*)\s*NOSONAR\b`)},
		{rule: RuleDebugLeftover, re: regexp.MustCompile(`\bPauseAsync\s*\(\s*\)|\bDebugger\.Break\s*\(\s*\)`)},
		{rule: RuleInsecureClient, re: regexp.MustCompile(`\bIgnoreHTTPSErrors\s*=\s*true\b`)},
	}
	csharpTestExtraRules = []rulePattern{
		{rule: RuleHardSleep, re: regexp.MustCompile(`\b(?:Thread\.Sleep|Task\.Delay)\s*\(|\bWaitForTimeoutAsync\s*\(`)},
		{rule: RuleEmptyCatch, re: regexp.MustCompile(`\bcatch(?:\s*\([^)]*\))?\s*\{\s*\}`)},
		{rule: RuleFragileSelector, re: regexp.MustCompile(`\.Locator\s*\(\s*\$?@?"(?:xpath=|//)`), matchStrings: true},
		hardcodedSecretRule,
		prodURLInTestRule,
	}
	hardcodedSecretValueRe = regexp.MustCompile(`Bearer\s+eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}(?:\.[A-Za-z0-9_-]+)?` +
		`|\bAKIA[0-9A-Z]{16}\b` +
		`|\bgh[pousr]_[A-Za-z0-9]{20,}\b` +
		`|\bsk-(?:proj-|ant-|live-)[A-Za-z0-9_-]{16,}\b` +
		`|\bglpat-[A-Za-z0-9_-]{16,}\b` +
		`|\bxox[baprs]-[0-9A-Za-z-]{10,}\b` +
		`|-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----`)
	hardcodedSecretRule = rulePattern{
		rule: RuleHardcodedSecret,
		re: regexp.MustCompile(hardcodedSecretValueRe.String() +
			`|\bconsole\.(?:log|info|warn|error|debug)\s*\([^)]*\bprocess\.env(?:\.[A-Z0-9_]*|\[\s*['"][A-Z0-9_]*)(?:KEY|SECRET|TOKEN|PASS|PWD|CRED)` +
			`|\bprint\s*\([^)]*\bos\.(?:environ|getenv)\b[^)]*(?:KEY|SECRET|TOKEN|PASS|PWD|CRED)` +
			`|\bfmt\.(?:Print|Println|Printf)\s*\([^)]*\bos\.Getenv\s*\([^)]*(?:KEY|SECRET|TOKEN|PASS|PWD|CRED)`),
		matchStrings: true,
	}
	prodURLInTestRule = rulePattern{
		rule:         RuleProdURLInTest,
		re:           regexp.MustCompile(`https?://(?:(?:prod|production|live)\.[A-Za-z0-9.-]+|[A-Za-z0-9.-]+\.(?:prod|production)\.[A-Za-z0-9.-]+)`),
		unless:       regexp.MustCompile(`(?i)example\.(?:com|org|net|test)|localhost|127\.0\.0\.1|\.local\b|\.invalid\b`),
		matchStrings: true,
	}
	// Python rules are tried in order and the first match wins (one finding
	// per line). "# type: ignore" stays under suppress-lint, where it has
	// always been reported, so existing audit baselines keep matching it.
	// pySkipRule is the named Python skip rule: referenced by name (not by
	// slice index) in the block scanner and the empty-test dedup below.
	pySkipRule = rulePattern{
		// Markers (decorators, `pytestmark = ...`, `pytest.param(..., marks=...)`),
		// imperative skips/xfails, importorskip, and unittest equivalents.
		rule: RuleSkipTest,
		re: regexp.MustCompile(`\bpytest\.mark\.(?:skip(?:if)?|xfail)\b` +
			`|\bpytest\.(?:skip|xfail|importorskip)\s*\(` +
			`|@unittest\.(?:skip(?:If|Unless)?|expectedFailure)\b` +
			`|\bunittest\.SkipTest\b|\bself\.skipTest\s*\(`),
	}
	pyRules = []rulePattern{
		pySkipRule,
		{rule: RuleSuppressLint, re: regexp.MustCompile(`#\s*(?:noqa|type:\s*ignore)\b` +
			`|#\s*(?:ruff|flake8)\s*:\s*noqa\b` +
			`|#\s*pylint\s*:\s*disable\b`)},
		{rule: RuleSuppressType, re: regexp.MustCompile(`#\s*pyright\s*:\s*ignore\b` +
			`|#\s*mypy\s*:\s*(?:ignore-errors|disable-error-code)\b`)},
		{rule: RuleDebugLeftover, re: regexp.MustCompile(`\bbreakpoint\s*\(\s*\)|\bpdb\.set_trace\s*\(\s*\)|\b(?:page|frame)\.pause\s*\(\s*\)`)},
		{rule: RuleInsecureClient, re: regexp.MustCompile(`\bverify\s*=\s*False\b|\bignore_https_errors\s*=\s*True\b`)},
	}
	ciWorkflowRules = []rulePattern{
		{rule: RuleCIContinueOnError, re: regexp.MustCompile(`^\s*(?:-\s+)?continue-on-error\s*:\s*true\b`)},
		{rule: RuleRunnerWeakening, re: regexp.MustCompile(`--passWithNoTests\b|\bpytest\b[^\n]*\s(?:-k\s+["']?not\b|--deselect(?:=|\s))`)},
	}
	jsTestExtraRules = []rulePattern{
		{rule: RuleTautologyAssert, re: regexp.MustCompile(`\bexpect\s*\(\s*(?:true\s*\)\s*\.\s*(?:toBe\s*\(\s*true\s*\)|toEqual\s*\(\s*true\s*\)|toStrictEqual\s*\(\s*true\s*\)|toBeTruthy\s*\(\s*\))|false\s*\)\s*\.\s*(?:toBe\s*\(\s*false\s*\)|toEqual\s*\(\s*false\s*\)|toBeFalsy\s*\(\s*\))|1\s*\)\s*\.\s*toBe\s*\(\s*1\s*\))|\bassert\.(?:ok\s*\(\s*true\s*\)|(?:strictEqual|equal)\s*\(\s*true\s*,\s*true\s*\))`)},
		{rule: RuleEmptyCatch, re: regexp.MustCompile(`\bcatch\s*(?:\([^)]*\))?\s*\{\s*\}`)},
		{rule: RuleEmptyTest, re: regexp.MustCompile(`\b(?:it|test)\s*\([^)]*,\s*(?:async\s*)?(?:\([^)]*\)\s*=>|function\s*\([^)]*\))\s*\{\s*\}\s*\)`)},
		{rule: RuleHardSleep, re: regexp.MustCompile(`\.waitForTimeout\s*\(|\bnew\s+Promise\s*\(\s*(?:\([^)]*\)|\w+)\s*=>\s*\{?\s*setTimeout\s*\(|\bcy\.wait\s*\(\s*\d`)},
		{rule: RuleForcedAction, re: regexp.MustCompile(`\.(?:click|dblclick|tap|fill|check|uncheck|hover|selectOption|dragTo|setInputFiles|dispatchEvent)\s*\([^)]*[{,]\s*force\s*:\s*true\b`)},
		{rule: RuleFragileSelector, re: regexp.MustCompile(`\.nth\s*\(\s*\d+\s*\)`)},
		{rule: RuleFragileSelector, re: regexp.MustCompile(`\blocator\s*\(\s*['"\x60](?:xpath=|//)`), matchStrings: true},
		{rule: RuleFragileSelector, re: regexp.MustCompile(`\blocator\s*\(\s*['"\x60][^'"\x60]*#(?:ext-gen\d+|(?:button|textfield|combobox|gridview|panel|window|tab|menuitem)-\d+)[^'"\x60]*['"\x60]`), matchStrings: true},
		{rule: RuleRunnerWeakening, re: regexp.MustCompile(`\btest\.describe\.configure\s*\([^)]*\bretries\s*:\s*(?:[1-9]\d*|\[)`)},
		hardcodedSecretRule,
		prodURLInTestRule,
	}
	pyTestExtraRules = []rulePattern{
		{rule: RuleTautologyAssert, re: regexp.MustCompile(`^\s*assert\s+True(?:\s*(?:,|$))|\bassert(?:Equal\s*\(\s*True\s*,\s*True\s*\)|True\s*\(\s*True\s*\))`)},
		{rule: RuleEmptyCatch, re: regexp.MustCompile(`\bexcept\b[^:]*:\s*pass\b`)},
		{rule: RuleEmptyTest, re: regexp.MustCompile(`^\s*(?:async\s+)?def\s+test_\w+\s*\([^)]*\)\s*:\s*(?:pass|\.\.\.)\s*$`)},
		{rule: RuleHardSleep, re: regexp.MustCompile(`\b(?:time|asyncio)\.sleep\s*\(`)},
		{rule: RuleForcedAction, re: regexp.MustCompile(`\.(?:click|dblclick|tap|fill|check|uncheck|hover|select_option|drag_to|set_input_files|dispatch_event)\s*\([^)]*\bforce\s*=\s*True\b`)},
		{rule: RuleFragileSelector, re: regexp.MustCompile(`\.nth\s*\(\s*\d+\s*\)`)},
		{rule: RuleFragileSelector, re: regexp.MustCompile(`\blocator\s*\(\s*r?['"](?:xpath=|//)`), matchStrings: true},
		hardcodedSecretRule,
		prodURLInTestRule,
	}
	// Conditional retries (e.g. `retries: config.ci ? 1 : 0` in wdio.conf.ts)
	// are silent retries too: the ternary branch must fail the audit.
	runnerConfigRules = []rulePattern{
		{rule: RuleRunnerWeakening, re: regexp.MustCompile(`--passWithNoTests\b|["']?passWithNoTests["']?\s*:\s*true\b|\b(?:pytest|addopts)\b[^\n]*(?:-k\s+["']?not\b|--deselect(?:=|\s))|\bretries\s*:\s*(?:[1-9]\d*|\[|[^,\n]*\?\s*[1-9]\d*\s*:)`)},
	}

	waiverMarkerRe = regexp.MustCompile(`(?i)qakit-waiver\s*:\s*(.+)$`)
	optInMarkerRe  = regexp.MustCompile(`(?i)qakit-optin\s*:\s*(.+)$`)
	envNameRe      = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	waiverFieldRe  = regexp.MustCompile(`(\w+)\s*=\s*(?:"([^"]*)"|'([^']*)'|(\S+))`)
)

// Run scans opts.Dir for silent test skips, lint/type suppressions, and CI
// continue-on-error overrides, validating any adjacent `qakit-waiver:` comment.
func Run(opts Options) (Result, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = "."
	}
	info, err := os.Stat(dir)
	if err != nil {
		return Result{}, fmt.Errorf("stat target dir %s: %w", dir, err)
	}
	if !info.IsDir() {
		return Result{}, fmt.Errorf("target path %s is not a directory", dir)
	}

	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	excludes := make([]string, 0, len(opts.Exclude))
	rawDisables := make([]string, 0, len(opts.Disable))
	// Merge repository-level audit.exclude and audit.disable from .qakit.json
	// when present so CLI, CI, and MCP runs share the same policy automatically.
	// A workspace with "extends" merges its ancestors' settings first.
	m, loadErr := manifest.Load(dir)
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		return Result{}, fmt.Errorf("load %s: %w", manifest.FileName, loadErr)
	}
	if loadErr == nil && strings.TrimSpace(m.Extends) != "" {
		inh, ierr := manifest.ResolveInheritance(dir)
		if ierr != nil {
			return Result{}, fmt.Errorf("resolve audit excludes: %w", ierr)
		}
		excludes = append(excludes, inh.AuditExclude...)
		rawDisables = append(rawDisables, inh.AuditDisable...)
	} else if loadErr == nil && m.Audit != nil {
		for _, ex := range m.Audit.Exclude {
			ex = strings.Trim(filepath.ToSlash(strings.TrimSpace(ex)), "/")
			if ex != "" {
				excludes = append(excludes, ex)
			}
		}
		rawDisables = append(rawDisables, m.Audit.Disable...)
	}
	rawDisables = append(rawDisables, opts.Disable...)
	disabledRules, disabledList, derr := resolveDisabledRules(rawDisables)
	if derr != nil {
		return Result{}, derr
	}
	for _, ex := range opts.Exclude {
		ex = strings.Trim(filepath.ToSlash(strings.TrimSpace(ex)), "/")
		if ex != "" {
			excludes = append(excludes, ex)
		}
	}

	// When --since is set, resolve the changed lines once and filter findings
	// to those lines only.
	var changed map[string]map[int]bool
	if opts.Since != "" {
		changed, err = changedLinesSince(dir, opts.Since)
		if err != nil {
			return Result{}, fmt.Errorf("resolve --since %s: %w", opts.Since, err)
		}
	}

	res := Result{Dir: dir, DisabledRules: disabledList}
	// allWaivers counts active waivers before the --since filter: the ratchet
	// compares it with the whole tree at the base ref, never a changed-line subset.
	allWaivers := 0
	// Cross-file rules (duplicate-test, missing-timeout) collect raw material
	// during the same walk and emit waiver-aware findings after it.
	crossFile := newCrossFileCollector(disabledRules)
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if relSlash == "." {
			return nil
		}

		if d.IsDir() {
			if defaultSkipDirs[d.Name()] || isExcluded(relSlash, d.Name(), excludes) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if isExcluded(relSlash, d.Name(), excludes) {
			return nil
		}

		rules := filterDisabledRules(rulesForFile(relSlash), disabledRules)
		if len(rules) == 0 {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", relSlash, err)
		}
		if isBinary(data) {
			return nil
		}

		res.ScannedFiles++
		crossFile.collect(relSlash, data)
		findings, waivers, optIns := scanFile(relSlash, data, rules, today)
		if len(disabledRules) > 0 {
			findings = filterDisabledFindings(findings, disabledRules)
			waivers = filterDisabledFindings(waivers, disabledRules)
			optIns = filterDisabledFindings(optIns, disabledRules)
		}
		allWaivers += len(waivers)
		if changed != nil {
			findings = filterChanged(findings, changed[relSlash])
			waivers = filterChanged(waivers, changed[relSlash])
			optIns = filterChanged(optIns, changed[relSlash])
		}
		res.Findings = append(res.Findings, findings...)
		res.Waivers = append(res.Waivers, waivers...)
		res.OptIns = append(res.OptIns, optIns...)
		return nil
	})
	if err != nil {
		return Result{}, err
	}

	// Cross-file findings join the same pipeline as per-line ones: disabled
	// filtering, --since line filtering, then waiver counting for the ratchet.
	cfFindings, cfWaivers, cfOptIns := crossFile.findings(dir, today)
	if len(disabledRules) > 0 {
		cfFindings = filterDisabledFindings(cfFindings, disabledRules)
		cfWaivers = filterDisabledFindings(cfWaivers, disabledRules)
		cfOptIns = filterDisabledFindings(cfOptIns, disabledRules)
	}
	allWaivers += len(cfWaivers)
	if changed != nil {
		// Cross-file findings span several files, so each finding is filtered
		// by the changed lines of its own path.
		cfFindings = filterChangedAcrossPaths(cfFindings, changed)
		cfWaivers = filterChangedAcrossPaths(cfWaivers, changed)
		cfOptIns = filterChangedAcrossPaths(cfOptIns, changed)
	}
	res.Findings = append(res.Findings, cfFindings...)
	res.Waivers = append(res.Waivers, cfWaivers...)
	res.OptIns = append(res.OptIns, cfOptIns...)

	sortFindings(res.Findings)
	sortFindings(res.Waivers)
	sortFindings(res.OptIns)

	if !opts.IgnoreBaseline {
		path := ResolveBaselinePath(dir, opts.BaselinePath)
		b, err := LoadBaseline(path)
		if err != nil {
			return Result{}, err
		}
		if b == nil && opts.BaselinePath != "" {
			return Result{}, fmt.Errorf("audit baseline %s does not exist (create it with --write-baseline)", path)
		}
		if b != nil {
			res.Baseline = path
			applyBaseline(&res, b)
			// With --since the scan only covers changed lines, so baseline
			// entries outside the diff are not "stale" (the debt may still
			// exist on unchanged lines). Suppress the misleading counter.
			if opts.Since != "" {
				res.StaleBaseline = 0
			}
		}
	}

	for _, f := range res.Findings {
		switch f.Status {
		case StatusUnwaived:
			res.Unwaived++
		case StatusInvalidWaiver:
			res.Invalid++
		case StatusExpiredWaiver:
			res.Expired++
		}
	}
	res.Waived = len(res.Waivers)
	res.OptedIn = len(res.OptIns)
	if opts.ExpiringWithinDays < 0 {
		return Result{}, fmt.Errorf("expiring-within must be non-negative, got %d", opts.ExpiringWithinDays)
	}
	if opts.ExpiringWithinDays > 0 {
		cutoff := today.AddDate(0, 0, opts.ExpiringWithinDays)
		for _, w := range res.Waivers {
			if w.Waiver == nil || w.Waiver.Expires == "" {
				continue
			}
			exp, err := time.Parse("2006-01-02", w.Waiver.Expires)
			if err != nil {
				continue
			}
			if !exp.After(cutoff) {
				res.ExpiringWaivers = append(res.ExpiringWaivers, w)
			}
		}
		res.ExpiringSoon = len(res.ExpiringWaivers)
	}
	if opts.Ratchet {
		ratchetFindings, err := runRatchet(dir, opts.Since, excludes, opts.BaselinePath, allWaivers, today)
		if err != nil {
			return Result{}, err
		}
		for _, rf := range ratchetFindings {
			res.Findings = append(res.Findings, rf)
			res.Unwaived++
		}
		sortFindings(res.Findings)
	}
	res.Passed = len(res.Findings) == 0
	return res, nil
}

func isExcluded(relSlash, baseName string, excludes []string) bool {
	for _, ex := range excludes {
		if relSlash == ex || baseName == ex || strings.HasPrefix(relSlash, ex+"/") {
			return true
		}
		if ok, _ := path.Match(ex, relSlash); ok {
			return true
		}
		if ok, _ := path.Match(ex, baseName); ok {
			return true
		}
	}
	return false
}

func isJSTestFile(lower string) bool {
	base := path.Base(lower)
	return strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") ||
		strings.Contains(lower, "/__tests__/") || strings.HasPrefix(lower, "__tests__/")
}

func isPyTestFile(lower string) bool {
	base := path.Base(lower)
	return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")
}

func isJavaTestFile(lower string) bool {
	base := path.Base(lower)
	return strings.HasSuffix(base, "test.java") || strings.HasSuffix(base, "tests.java") ||
		strings.HasSuffix(base, "it.java") || strings.HasPrefix(base, "test") ||
		strings.Contains(lower, "/src/test/") || strings.HasPrefix(lower, "src/test/")
}

func isCSharpTestFile(lower string) bool {
	base := path.Base(lower)
	return strings.HasSuffix(base, "test.cs") || strings.HasSuffix(base, "tests.cs") ||
		strings.HasSuffix(base, "spec.cs") ||
		strings.Contains(lower, "/tests/") || strings.HasPrefix(lower, "tests/")
}

func isRunnerConfigFile(lower string) bool {
	base := path.Base(lower)
	switch base {
	case "package.json", "pyproject.toml", "pytest.ini", "tox.ini", "setup.cfg":
		return true
	}
	return strings.HasPrefix(base, "vitest.config.") ||
		strings.HasPrefix(base, "jest.config.") ||
		strings.HasPrefix(base, "playwright.config.") ||
		strings.HasPrefix(base, "wdio.conf.")
}

func rulesForFile(relSlash string) []rulePattern {
	lower := strings.ToLower(relSlash)
	if strings.HasSuffix(lower, ".min.js") || strings.HasSuffix(lower, ".min.mjs") {
		return nil
	}
	if strings.HasPrefix(lower, ".github/workflows/") && (strings.HasSuffix(lower, ".yml") || strings.HasSuffix(lower, ".yaml")) {
		return ciWorkflowRules
	}
	if isRunnerConfigFile(lower) {
		if filepath.Ext(lower) == ".ts" || filepath.Ext(lower) == ".js" || filepath.Ext(lower) == ".mjs" || filepath.Ext(lower) == ".cjs" || filepath.Ext(lower) == ".mts" || filepath.Ext(lower) == ".cts" {
			return append(append([]rulePattern(nil), jsRules...), runnerConfigRules...)
		}
		return runnerConfigRules
	}
	switch filepath.Ext(lower) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		if isJSTestFile(lower) {
			return append(append([]rulePattern(nil), jsRules...), jsTestExtraRules...)
		}
		return jsRules
	case ".go":
		if strings.HasSuffix(lower, "_test.go") {
			return []rulePattern{goTestSkipRule, goTestSleepRule, goLintRule, goInsecureRule, hardcodedSecretRule, prodURLInTestRule}
		}
		return []rulePattern{goLintRule, goInsecureRule}
	case ".py":
		if isPyTestFile(lower) {
			return append(append([]rulePattern(nil), pyRules...), pyTestExtraRules...)
		}
		return pyRules
	case ".java":
		if isJavaTestFile(lower) {
			return append(append([]rulePattern(nil), javaRules...), javaTestExtraRules...)
		}
		return javaRules
	case ".cs":
		if isCSharpTestFile(lower) {
			return append(append([]rulePattern(nil), csharpRules...), csharpTestExtraRules...)
		}
		return csharpRules
	default:
		return nil
	}
}

func resolveDisabledRules(raw []string) (map[Rule]bool, []string, error) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	disabled := map[Rule]bool{}
	var list []string
	for _, item := range raw {
		norm := Rule(strings.ToLower(strings.TrimSpace(item)))
		if norm == "" {
			continue
		}
		if norm == RuleRatchetRegression {
			return nil, nil, fmt.Errorf("audit.disable: refusing to disable %q", RuleRatchetRegression)
		}
		if _, ok := ruleDescriptions[norm]; !ok {
			valid := make([]string, 0, len(allSARIFRules))
			for _, r := range allSARIFRules {
				if r != RuleRatchetRegression {
					valid = append(valid, string(r))
				}
			}
			return nil, nil, fmt.Errorf("audit.disable: unknown rule %q (known: %s)", item, strings.Join(valid, ", "))
		}
		if !disabled[norm] {
			disabled[norm] = true
			list = append(list, string(norm))
		}
	}
	sort.Strings(list)
	return disabled, list, nil
}

func filterDisabledRules(rules []rulePattern, disabled map[Rule]bool) []rulePattern {
	if len(disabled) == 0 || len(rules) == 0 {
		return rules
	}
	out := make([]rulePattern, 0, len(rules))
	for _, rp := range rules {
		if !disabled[rp.rule] {
			out = append(out, rp)
		}
	}
	return out
}

func filterDisabledFindings(in []Finding, disabled map[Rule]bool) []Finding {
	if len(disabled) == 0 || len(in) == 0 {
		return in
	}
	out := make([]Finding, 0, len(in))
	for _, f := range in {
		if !disabled[f.Rule] {
			out = append(out, f)
		}
	}
	return out
}

func isBinary(data []byte) bool {
	// UTF-16 BOMs mark text encodings, not binary content: a file starting
	// with FF FE or FE FF is UTF-16 text even though it contains NUL bytes.
	// (UTF-32 LE starts with FF FE 00 00, which the UTF-16 LE check already
	// covers; UTF-32 BE starts with 00 00 FE FF and is caught here too.)
	if len(data) >= 2 {
		if data[0] == 0xFF && data[1] == 0xFE { // UTF-16 LE / UTF-32 LE
			return false
		}
		if data[0] == 0xFE && data[1] == 0xFF { // UTF-16 BE
			return false
		}
	}
	if len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0xFE && data[3] == 0xFF { // UTF-32 BE
		return false
	}
	limit := len(data)
	if limit > 8192 {
		limit = 8192
	}
	return bytes.IndexByte(data[:limit], 0) >= 0
}

func scanFile(relSlash string, data []byte, rules []rulePattern, today time.Time) (findings, waivers, optIns []Finding) {
	decoded := decodeText(data)
	lines := splitLines(decoded)
	lang := langForFile(relSlash)
	codeLines, noCommentLines := maskSource(string(decoded), lang)

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		codeLine := line
		if i < len(codeLines) {
			codeLine = codeLines[i]
		}
		noCommentLine := line
		if i < len(noCommentLines) {
			noCommentLine = noCommentLines[i]
		}
		commentLine := commentOnlyLine(line, noCommentLine, lang)
		matchedRules := map[Rule]bool{}
		for _, rp := range rules {
			if matchedRules[rp.rule] {
				continue
			}
			// Do not double-report an empty body on a test line that already
			// triggered skip-test (e.g. `test.skip("...", () => {})`).
			if rp.rule == RuleEmptyTest && matchedRules[RuleSkipTest] {
				continue
			}
			if lang == langPython && rp.rule == RuleEmptyTest && i > 0 && i-1 < len(codeLines) && pySkipRule.re.MatchString(codeLines[i-1]) {
				continue
			}
			// Executable skip rules match against codeLines (strings and
			// comments masked out); lint/type rules match against commentLine
			// (only comment text preserved) so string literals never trigger
			// false positives; CI YAML rules match against the raw line.
			target := line
			isCodeRule := false
			switch rp.rule {
			case RuleSkipTest, RuleTautologyAssert, RuleEmptyCatch, RuleEmptyTest,
				RuleHardSleep, RuleForcedAction, RuleFragileSelector, RuleDebugLeftover, RuleInsecureClient,
				RuleHardcodedSecret, RuleProdURLInTest:
				isCodeRule = true
				if rp.matchStrings {
					target = noCommentLine
				} else {
					target = codeLine
				}
			case RuleSuppressLint, RuleSuppressType:
				target = commentLine
			case RuleRunnerWeakening:
				if lang == langJS {
					isCodeRule = true
					target = codeLine
				}
			}
			if !rp.re.MatchString(target) || (rp.unless != nil && rp.unless.MatchString(target)) {
				continue
			}
			if isCodeRule && isCommentOnlyLineAt(lines, noCommentLines, i, lang) {
				continue
			}
			matchedRules[rp.rule] = true

			snippetSrc := trimmed
			if rp.rule == RuleHardcodedSecret {
				snippetSrc = hardcodedSecretValueRe.ReplaceAllString(snippetSrc, "<redacted:secret>")
			}
			w, found := findAdjacentWaiver(lines, noCommentLines, i, lang)
			f := Finding{
				Path:    relSlash,
				Line:    i + 1,
				Rule:    rp.rule,
				Snippet: truncateSnippet(snippetSrc, 120),
			}
			switch {
			case !found:
				f.Status = StatusUnwaived
				findings = append(findings, f)
			case w.OptIn:
				f.Waiver = w
				f.Status = evaluateOptIn(w, rp.rule, noCommentLines)
				if f.Status == StatusOptIn {
					optIns = append(optIns, f)
				} else {
					findings = append(findings, f)
				}
			default:
				f.Waiver = w
				status := evaluateWaiver(w, today)
				f.Status = status
				if status == StatusWaived {
					waivers = append(waivers, f)
				} else {
					findings = append(findings, f)
				}
			}
		}
	}
	if lang == langPython && isPyTestFile(strings.ToLower(relSlash)) {
		extraF, extraW, extraO := scanPythonMultilineEmpty(relSlash, lines, codeLines, noCommentLines, today)
		findings = append(findings, extraF...)
		waivers = append(waivers, extraW...)
		optIns = append(optIns, extraO...)
	}
	// Block-level anti-slop rules (assertion-free-test, weak-only-assert,
	// multi-line swallowed errors) on test files, per language.
	lower := strings.ToLower(relSlash)
	if (lang == langJS && isJSTestFile(lower)) ||
		(lang == langPython && isPyTestFile(lower)) ||
		(lang == langGo && strings.HasSuffix(lower, "_test.go")) ||
		(lang == langJava && isJavaTestFile(lower)) ||
		(lang == langCSharp && isCSharpTestFile(lower)) {
		bf, bw, bo := scanBlocks(relSlash, lines, codeLines, noCommentLines, lang, today)
		findings = append(findings, bf...)
		waivers = append(waivers, bw...)
		optIns = append(optIns, bo...)
	}
	return findings, waivers, optIns
}

var (
	pyDefTestHeaderRe = regexp.MustCompile(`^\s*(?:async\s+)?def\s+test_\w+\s*\([^)]*\)\s*(?:->\s*[^:]+)?:\s*$`)
	pyExceptHeaderRe  = regexp.MustCompile(`^\s*except\b[^:]*:\s*$`)
	pyPassOnlyRe      = regexp.MustCompile(`^\s*(?:pass|\.\.\.)\s*$`)
)

func scanPythonMultilineEmpty(relSlash string, lines, codeLines, noCommentLines []string, today time.Time) (findings, waivers, optIns []Finding) {
	for i := 0; i < len(codeLines); i++ {
		var rule Rule
		switch {
		case pyDefTestHeaderRe.MatchString(codeLines[i]):
			// Skip reporting empty-test when the function is already decorated
			// with a skip/xfail marker on the immediately preceding line.
			if i > 0 && pySkipRule.re.MatchString(codeLines[i-1]) {
				continue
			}
			rule = RuleEmptyTest
		case pyExceptHeaderRe.MatchString(codeLines[i]):
			rule = RuleEmptyCatch
		default:
			continue
		}
		headerIndent := leadingSpaces(codeLines[i])
		// Find first non-empty, non-comment body line.
		j := i + 1
		for j < len(codeLines) && strings.TrimSpace(codeLines[j]) == "" {
			j++
		}
		if j >= len(codeLines) || leadingSpaces(codeLines[j]) <= headerIndent || !pyPassOnlyRe.MatchString(codeLines[j]) {
			continue
		}
		// Ensure there are no further body statements at the same or deeper indent.
		k := j + 1
		for k < len(codeLines) && strings.TrimSpace(codeLines[k]) == "" {
			k++
		}
		if k < len(codeLines) && leadingSpaces(codeLines[k]) > headerIndent {
			continue
		}

		w, found := findAdjacentWaiver(lines, noCommentLines, i, langPython)
		f := Finding{
			Path:    relSlash,
			Line:    i + 1,
			Rule:    rule,
			Snippet: truncateSnippet(strings.TrimSpace(lines[i]), 120),
		}
		switch {
		case !found:
			f.Status = StatusUnwaived
			findings = append(findings, f)
		case w.OptIn:
			f.Waiver = w
			f.Status = evaluateOptIn(w, rule, noCommentLines)
			if f.Status == StatusOptIn {
				optIns = append(optIns, f)
			} else {
				findings = append(findings, f)
			}
		default:
			f.Waiver = w
			status := evaluateWaiver(w, today)
			f.Status = status
			if status == StatusWaived {
				waivers = append(waivers, f)
			} else {
				findings = append(findings, f)
			}
		}
	}
	return findings, waivers, optIns
}

func leadingSpaces(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

// commentOnlyLine extracts only the comment portions of line using the
// line-aligned noComment view from maskSource (where comments are replaced
// with spaces). For non-lexed languages (YAML), the raw line is returned.
func commentOnlyLine(line, noComment string, lang sourceLang) string {
	if lang == langNone || len(line) != len(noComment) {
		return line
	}
	buf := make([]byte, len(line))
	for i := 0; i < len(line); i++ {
		if noComment[i] == ' ' && line[i] != ' ' {
			buf[i] = line[i]
		} else {
			buf[i] = ' '
		}
	}
	return string(buf)
}

func isCommentOnlyLineAt(lines, noCommentLines []string, idx int, lang sourceLang) bool {
	trimmed := strings.TrimSpace(lines[idx])
	if trimmed == "" {
		return false
	}
	if lang != langNone && idx < len(noCommentLines) {
		return strings.TrimSpace(noCommentLines[idx]) == ""
	}
	return strings.HasPrefix(trimmed, "#")
}

// findAdjacentWaiver looks for a `qakit-waiver:` comment on the finding line
// itself or within the 2 immediately preceding comment lines.
func findAdjacentWaiver(lines, noCommentLines []string, idx int, lang sourceLang) (*Waiver, bool) {
	noComm := lines[idx]
	if idx < len(noCommentLines) {
		noComm = noCommentLines[idx]
	}
	if w, ok := parseWaiverLine(commentOnlyLine(lines[idx], noComm, lang)); ok {
		return w, true
	}
	for back := 1; back <= 2 && idx-back >= 0; back++ {
		prev := strings.TrimSpace(lines[idx-back])
		if prev == "" {
			break
		}
		if !isCommentOnlyLineAt(lines, noCommentLines, idx-back, lang) {
			break
		}
		prevNoComm := lines[idx-back]
		if idx-back < len(noCommentLines) {
			prevNoComm = noCommentLines[idx-back]
		}
		if w, ok := parseWaiverLine(commentOnlyLine(lines[idx-back], prevNoComm, lang)); ok {
			return w, true
		}
	}
	return nil, false
}

// parseWaiverLine parses `qakit-waiver: owner=@alice expires=2026-12-31 reason="..."`.
func parseWaiverLine(line string) (*Waiver, bool) {
	optIn := false
	m := waiverMarkerRe.FindStringSubmatch(line)
	if len(m) < 2 {
		if m = optInMarkerRe.FindStringSubmatch(line); len(m) < 2 {
			return nil, false
		}
		optIn = true
	}
	body := strings.TrimSpace(m[1])
	body = strings.TrimSuffix(body, "*/")
	body = strings.TrimSpace(body)

	w := &Waiver{OptIn: optIn}
	for _, fm := range waiverFieldRe.FindAllStringSubmatch(body, -1) {
		key := strings.ToLower(fm[1])
		val := fm[2]
		if val == "" {
			val = fm[3]
		}
		if val == "" {
			val = fm[4]
		}
		val = strings.TrimSpace(val)
		switch key {
		case "owner":
			w.Owner = val
		case "expires":
			w.Expires = val
		case "reason":
			w.Reason = val
		case "env":
			for _, name := range strings.Split(val, ",") {
				if name = strings.TrimSpace(name); name != "" {
					w.Env = append(w.Env, name)
				}
			}
		}
	}
	return w, true
}

// evaluateOptIn validates a `qakit-optin:` comment. It is accepted only on a
// skip, with a reason, and with environment variable names that the file
// actually reads outside opt-in comments: the skip must be gated on
// configuration, not merely labeled as such.
func evaluateOptIn(w *Waiver, rule Rule, lines []string) Status {
	if rule != RuleSkipTest {
		w.Error = fmt.Sprintf("qakit-optin only applies to skipped tests, not %s; use a qakit-waiver", rule)
		return StatusInvalidWaiver
	}
	var problems []string
	if w.Reason == "" {
		problems = append(problems, "missing reason")
	}
	if len(w.Env) == 0 {
		problems = append(problems, "missing env (the variables that enable the test)")
	}
	for _, name := range w.Env {
		switch {
		case !envNameRe.MatchString(name):
			problems = append(problems, fmt.Sprintf("invalid env name %q (expected UPPER_SNAKE_CASE)", name))
		case !readsEnvName(lines, name):
			problems = append(problems, fmt.Sprintf("env %s is never referenced in this file", name))
		}
	}
	if len(problems) > 0 {
		w.Error = "invalid qakit-optin: " + strings.Join(problems, "; ")
		return StatusInvalidWaiver
	}
	return StatusOptIn
}

// readsEnvName reports whether name appears as a whole word on a line that is
// not itself a qakit-optin comment.
func readsEnvName(lines []string, name string) bool {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
	for _, line := range lines {
		if optInMarkerRe.MatchString(line) {
			continue
		}
		if re.MatchString(line) {
			return true
		}
	}
	return false
}

func evaluateWaiver(w *Waiver, today time.Time) Status {
	var missing []string
	if w.Owner == "" {
		missing = append(missing, "owner")
	}
	if w.Expires == "" {
		missing = append(missing, "expires")
	}
	if w.Reason == "" {
		missing = append(missing, "reason")
	}
	if len(missing) > 0 {
		w.Error = fmt.Sprintf("missing required waiver field(s): %s", strings.Join(missing, ", "))
		return StatusInvalidWaiver
	}
	exp, err := time.Parse("2006-01-02", w.Expires)
	if err != nil {
		w.Error = fmt.Sprintf("invalid expires date %q (expected YYYY-MM-DD)", w.Expires)
		return StatusInvalidWaiver
	}
	if exp.Before(today) {
		w.Error = fmt.Sprintf("waiver expired on %s", w.Expires)
		return StatusExpiredWaiver
	}
	return StatusWaived
}

func truncateSnippet(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	limit := maxLen - 3
	// Cut on a UTF-8 rune boundary so JSON/SARIF output stays valid UTF-8.
	cut := 0
	for i := range s {
		if i > limit {
			break
		}
		cut = i
	}
	return s[:cut] + "..."
}

func sortFindings(items []Finding) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Path != items[j].Path {
			return items[i].Path < items[j].Path
		}
		if items[i].Line != items[j].Line {
			return items[i].Line < items[j].Line
		}
		return items[i].Rule < items[j].Rule
	})
}
