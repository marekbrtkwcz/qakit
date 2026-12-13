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
)

// Options configures a silent-skip and waiver audit.
type Options struct {
	Dir string
	// Exclude skips additional relative slash-separated paths or directory names.
	Exclude []string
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
}

var (
	jsRules = []rulePattern{
		// Direct skips/focus, vitest skipIf/runIf, and node:test / mocha
		// imperative skips (t.skip(), this.skip()).
		{rule: RuleSkipTest, re: regexp.MustCompile(`\b(?:test|it|describe|suite)\.(?:skip|fixme|only|skipIf|runIf)\s*\(` +
			`|\bx(?:it|test|describe)\s*\(` +
			`|\b(?:t|this)\.skip\s*\(`)},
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
	}
	goTestSkipRule = rulePattern{
		rule: RuleSkipTest, re: regexp.MustCompile(`\b(?:[tbf]|tb)\.Skip(?:f|Now)?\s*\(`),
	}
	goLintRule = rulePattern{
		rule: RuleSuppressLint, re: regexp.MustCompile(`//\s*nolint(?::|$|\s)`),
	}
	// Python rules are tried in order and the first match wins (one finding
	// per line). "# type: ignore" stays under suppress-lint, where it has
	// always been reported, so existing audit baselines keep matching it.
	pyRules = []rulePattern{
		// Markers (decorators, `pytestmark = ...`, `pytest.param(..., marks=...)`),
		// imperative skips/xfails, importorskip, and unittest equivalents.
		{rule: RuleSkipTest, re: regexp.MustCompile(`\bpytest\.mark\.(?:skip(?:if)?|xfail)\b` +
			`|\bpytest\.(?:skip|xfail|importorskip)\s*\(` +
			`|@unittest\.(?:skip(?:If|Unless)?|expectedFailure)\b` +
			`|\bunittest\.SkipTest\b|\bself\.skipTest\s*\(`)},
		{rule: RuleSuppressLint, re: regexp.MustCompile(`#\s*(?:noqa|type:\s*ignore)\b` +
			`|#\s*(?:ruff|flake8)\s*:\s*noqa\b` +
			`|#\s*pylint\s*:\s*disable\b`)},
		{rule: RuleSuppressType, re: regexp.MustCompile(`#\s*pyright\s*:\s*ignore\b` +
			`|#\s*mypy\s*:\s*(?:ignore-errors|disable-error-code)\b`)},
	}
	ciWorkflowRules = []rulePattern{
		{rule: RuleCIContinueOnError, re: regexp.MustCompile(`^\s*(?:-\s+)?continue-on-error\s*:\s*true\b`)},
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
	// Merge repository-level audit.exclude from .qakit.json when present so
	// CLI, CI, and MCP runs share the same exclusions automatically.
	m, loadErr := manifest.Load(dir)
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		return Result{}, fmt.Errorf("load %s: %w", manifest.FileName, loadErr)
	}
	if loadErr == nil && m.Audit != nil {
		for _, ex := range m.Audit.Exclude {
			ex = strings.Trim(filepath.ToSlash(strings.TrimSpace(ex)), "/")
			if ex != "" {
				excludes = append(excludes, ex)
			}
		}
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

	res := Result{Dir: dir}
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

		rules := rulesForFile(relSlash)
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
		findings, waivers, optIns := scanFile(relSlash, data, rules, today)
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

func rulesForFile(relSlash string) []rulePattern {
	lower := strings.ToLower(relSlash)
	if strings.HasSuffix(lower, ".min.js") || strings.HasSuffix(lower, ".min.mjs") {
		return nil
	}
	if strings.HasPrefix(lower, ".github/workflows/") && (strings.HasSuffix(lower, ".yml") || strings.HasSuffix(lower, ".yaml")) {
		return ciWorkflowRules
	}
	switch filepath.Ext(lower) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return jsRules
	case ".go":
		if strings.HasSuffix(lower, "_test.go") {
			return []rulePattern{goTestSkipRule, goLintRule}
		}
		return []rulePattern{goLintRule}
	case ".py":
		return pyRules
	default:
		return nil
	}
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
			// Executable skip rules match against codeLines (strings and
			// comments masked out); lint/type rules match against commentLine
			// (only comment text preserved) so string literals never trigger
			// false positives; CI YAML rules match against the raw line.
			target := line
			switch rp.rule {
			case RuleSkipTest:
				target = codeLine
			case RuleSuppressLint, RuleSuppressType:
				target = commentLine
			}
			if !rp.re.MatchString(target) || (rp.unless != nil && rp.unless.MatchString(target)) {
				continue
			}
			if rp.rule == RuleSkipTest && isCommentOnlyLineAt(lines, noCommentLines, i, lang) {
				continue
			}
			matchedRules[rp.rule] = true

			w, found := findAdjacentWaiver(lines, noCommentLines, i, lang)
			f := Finding{
				Path:    relSlash,
				Line:    i + 1,
				Rule:    rp.rule,
				Snippet: truncateSnippet(trimmed, 120),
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
	return findings, waivers, optIns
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
