package audit

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Status classifies one detected skip/suppression site.
type Status string

const (
	StatusUnwaived      Status = "unwaived"
	StatusInvalidWaiver Status = "invalid-waiver"
	StatusExpiredWaiver Status = "expired-waiver"
	StatusWaived        Status = "waived"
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
}

// Waiver holds the parsed metadata from a `qakit-waiver:` comment.
type Waiver struct {
	Owner   string `json:"owner,omitempty"`
	Expires string `json:"expires,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Error   string `json:"error,omitempty"`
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
}

var (
	jsRules = []rulePattern{
		{RuleSkipTest, regexp.MustCompile(`\b(?:test|it|describe)\.(?:skip|fixme|only)\s*\(|\bx(?:it|test|describe)\s*\(`)},
		{RuleSuppressLint, regexp.MustCompile(`(?://|/\*)\s*(?:eslint-disable(?:-next-line|-line)?|biome-ignore)\b`)},
		{RuleSuppressType, regexp.MustCompile(`//\s*@ts-(?:ignore|expect-error|nocheck)\b`)},
	}
	goTestSkipRule = rulePattern{
		RuleSkipTest, regexp.MustCompile(`\b[tb]\.Skip(?:f|Now)?\s*\(`),
	}
	goLintRule = rulePattern{
		RuleSuppressLint, regexp.MustCompile(`//\s*nolint(?::|$|\s)`),
	}
	pyRules = []rulePattern{
		{RuleSkipTest, regexp.MustCompile(`@pytest\.mark\.skip(?:if)?\b|\bpytest\.skip\s*\(|@unittest\.skip(?:If|Unless)?\b`)},
		{RuleSuppressLint, regexp.MustCompile(`#\s*(?:noqa|type:\s*ignore)\b`)},
	}
	ciWorkflowRules = []rulePattern{
		{RuleCIContinueOnError, regexp.MustCompile(`^\s*continue-on-error\s*:\s*true\b`)},
	}

	waiverMarkerRe = regexp.MustCompile(`(?i)qakit-waiver\s*:\s*(.+)$`)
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
	for _, ex := range opts.Exclude {
		ex = strings.Trim(filepath.ToSlash(strings.TrimSpace(ex)), "/")
		if ex != "" {
			excludes = append(excludes, ex)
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
		findings, waivers := scanFile(relSlash, data, rules, today)
		res.Findings = append(res.Findings, findings...)
		res.Waivers = append(res.Waivers, waivers...)
		return nil
	})
	if err != nil {
		return Result{}, err
	}

	sortFindings(res.Findings)
	sortFindings(res.Waivers)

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
	res.Passed = len(res.Findings) == 0
	return res, nil
}

func isExcluded(relSlash, baseName string, excludes []string) bool {
	for _, ex := range excludes {
		if relSlash == ex || baseName == ex || strings.HasPrefix(relSlash, ex+"/") {
			return true
		}
		if ok, _ := filepath.Match(ex, relSlash); ok {
			return true
		}
		if ok, _ := filepath.Match(ex, baseName); ok {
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
	limit := len(data)
	if limit > 8192 {
		limit = 8192
	}
	return bytes.IndexByte(data[:limit], 0) >= 0
}

func scanFile(relSlash string, data []byte, rules []rulePattern, today time.Time) (findings []Finding, waivers []Finding) {
	lines := splitLines(data)
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		for _, rp := range rules {
			if !rp.re.MatchString(line) {
				continue
			}
			// Skip-test patterns inside pure comment lines (not lint/type directives) are prose, not executed skips.
			if rp.rule == RuleSkipTest && isCommentOnlyLine(trimmed) {
				continue
			}

			w, found := findAdjacentWaiver(lines, i)
			f := Finding{
				Path:    relSlash,
				Line:    i + 1,
				Rule:    rp.rule,
				Snippet: truncateSnippet(trimmed, 120),
			}
			if !found {
				f.Status = StatusUnwaived
				findings = append(findings, f)
			} else {
				f.Waiver = w
				status := evaluateWaiver(w, today)
				f.Status = status
				if status == StatusWaived {
					waivers = append(waivers, f)
				} else {
					findings = append(findings, f)
				}
			}
			break // one finding per line
		}
	}
	return findings, waivers
}

func isCommentOnlyLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "//") ||
		strings.HasPrefix(trimmed, "#") ||
		strings.HasPrefix(trimmed, "/*") ||
		strings.HasPrefix(trimmed, "*")
}

// findAdjacentWaiver looks for a `qakit-waiver:` comment on the finding line
// itself or within the 2 immediately preceding comment lines.
func findAdjacentWaiver(lines []string, idx int) (*Waiver, bool) {
	if w, ok := parseWaiverLine(lines[idx]); ok {
		return w, true
	}
	for back := 1; back <= 2 && idx-back >= 0; back++ {
		prev := strings.TrimSpace(lines[idx-back])
		if prev == "" {
			break
		}
		if !isCommentOnlyLine(prev) {
			break
		}
		if w, ok := parseWaiverLine(prev); ok {
			return w, true
		}
	}
	return nil, false
}

// parseWaiverLine parses `qakit-waiver: owner=@alice expires=2026-12-31 reason="..."`.
func parseWaiverLine(line string) (*Waiver, bool) {
	m := waiverMarkerRe.FindStringSubmatch(line)
	if len(m) < 2 {
		return nil, false
	}
	body := strings.TrimSpace(m[1])
	body = strings.TrimSuffix(body, "*/")
	body = strings.TrimSpace(body)

	w := &Waiver{}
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
		}
	}
	return w, true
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

func splitLines(data []byte) []string {
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return lines
}

func truncateSnippet(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func sortFindings(items []Finding) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Path != items[j].Path {
			return items[i].Path < items[j].Path
		}
		return items[i].Line < items[j].Line
	})
}
