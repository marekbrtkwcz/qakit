package audit

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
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
	// Since limits the audit to lines changed since the given git ref
	// (e.g. "HEAD~3", a branch name, or a commit SHA). Empty scans everything.
	// Only findings on added/modified lines are reported; unchanged lines are
	// not re-reported even if they contain skips.
	Since string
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
	// Python rules are tried in order and the first match wins (one finding
	// per line). "# type: ignore" stays under suppress-lint, where it has
	// always been reported, so existing audit baselines keep matching it.
	pyRules = []rulePattern{
		// Markers (decorators, `pytestmark = ...`, `pytest.param(..., marks=...)`),
		// imperative skips/xfails, importorskip, and unittest equivalents.
		{RuleSkipTest, regexp.MustCompile(`\bpytest\.mark\.(?:skip(?:if)?|xfail)\b` +
			`|\bpytest\.(?:skip|xfail|importorskip)\s*\(` +
			`|@unittest\.(?:skip(?:If|Unless)?|expectedFailure)\b` +
			`|\bunittest\.SkipTest\b|\bself\.skipTest\s*\(`)},
		{RuleSuppressLint, regexp.MustCompile(`#\s*(?:noqa|type:\s*ignore)\b` +
			`|#\s*(?:ruff|flake8)\s*:\s*noqa\b` +
			`|#\s*pylint\s*:\s*disable\b`)},
		{RuleSuppressType, regexp.MustCompile(`#\s*pyright\s*:\s*ignore\b` +
			`|#\s*mypy\s*:\s*(?:ignore-errors|disable-error-code)\b`)},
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
		findings, waivers := scanFile(relSlash, data, rules, today)
		if changed != nil {
			findings = filterChanged(findings, changed[relSlash])
			waivers = filterChanged(waivers, changed[relSlash])
		}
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

// changedLinesSince returns a map of file -> set of added/modified line
// numbers (1-based) changed since the given ref, with paths relative to dir
// (so they match the audit's relSlash paths even when --dir is a subdirectory
// of the git work tree).
//
// The ref is resolved to a commit and then to its merge base with HEAD (the
// same base `since...HEAD` uses). A single `git diff <base>` against the
// working tree covers committed, staged and unstaged changes at once, and its
// "+" hunks are in working-tree line numbers, the same coordinates the audit
// scans. Untracked files count as entirely changed.
//
// Every git failure is an error: an unknown ref (a typo, or a ref missing from
// a shallow CI clone) must fail the audit, never turn it silently clean. A ref
// starting with '-' is rejected (it would be parsed as a git option such as
// --output=/path), and --end-of-options guards every call as well.
func changedLinesSince(dir, since string) (map[string]map[int]bool, error) {
	since = strings.TrimSpace(since)
	if since == "" {
		return nil, fmt.Errorf("empty --since ref")
	}
	if strings.HasPrefix(since, "-") {
		return nil, fmt.Errorf("refusing unsafe --since value %q: ref must not start with '-'", since)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	git := func(args ...string) ([]byte, error) {
		full := append([]string{"-C", dir, "-c", "core.quotePath=false"}, args...)
		cmd := exec.CommandContext(ctx, "git", full...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			if msg := strings.TrimSpace(stderr.String()); msg != "" {
				return nil, fmt.Errorf("git %s: %w: %s", args[0], err, msg)
			}
			return nil, fmt.Errorf("git %s: %w", args[0], err)
		}
		return out, nil
	}

	if _, err := git("rev-parse", "--show-toplevel"); err != nil {
		return nil, fmt.Errorf("%w (is %s inside a git work tree?)", err, dir)
	}
	commitOut, err := git("rev-parse", "--verify", "--quiet", "--end-of-options", since+"^{commit}")
	if err != nil {
		return nil, fmt.Errorf("unknown git ref %q (in a shallow clone, fetch it first): %w", since, err)
	}
	baseOut, err := git("merge-base", "--end-of-options", strings.TrimSpace(string(commitOut)), "HEAD")
	if err != nil {
		return nil, fmt.Errorf("no merge base between %q and HEAD: %w", since, err)
	}
	base := strings.TrimSpace(string(baseOut))

	// --relative limits the diff to dir and makes its paths dir-relative.
	diffOut, err := git("diff", "--no-ext-diff", "--no-color", "--unified=0", "--relative", "--end-of-options", base)
	if err != nil {
		return nil, err
	}
	res := parseDiffLines(string(diffOut))

	// Untracked files: every line counts as changed. ls-files run in dir
	// lists only paths under dir, relative to it.
	untracked, err := git("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	for _, rel := range strings.Split(strings.TrimRight(string(untracked), "\x00"), "\x00") {
		if rel == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			continue // vanished or unreadable: the walk reports read errors itself
		}
		lines := map[int]bool{}
		lineCount := bytes.Count(data, []byte("\n")) + 1
		for i := 1; i <= lineCount; i++ {
			lines[i] = true
		}
		res[rel] = lines
	}

	return res, nil
}

// parseDiffLines parses unified diff output with --unified=0 and extracts
// added line numbers per file. Only `+++ b/<path>` and `@@ ... +<start>,<count> @@`
// hunks are considered; context lines are absent with -U0.
func parseDiffLines(diff string) map[string]map[int]bool {
	res := map[string]map[int]bool{}
	var current string
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++ ") {
			// "+++ b/<path>" names the new file; "+++ /dev/null" (deletion)
			// ends the previous file so no later hunk is attributed to it.
			current = ""
			if path, ok := strings.CutPrefix(line, "+++ b/"); ok {
				current = path
			}
			if current != "" && res[current] == nil {
				res[current] = map[int]bool{}
			}
			continue
		}
		if current == "" || !strings.HasPrefix(line, "@@") {
			continue
		}
		// @@ -a,b +c,d @@  -> added lines are c..c+d-1 (",d" omitted means 1)
		start, count, ok := parseHunkNewRange(line)
		if !ok {
			continue
		}
		for i := 0; i < count; i++ {
			res[current][start+i] = true
		}
	}
	return res
}

// parseHunkNewRange extracts the new-file range "+c,d" from a hunk header
// "@@ -a,b +c,d @@". It reports false for a malformed header.
func parseHunkNewRange(header string) (start, count int, ok bool) {
	fields := strings.Fields(header)
	if len(fields) < 3 || fields[0] != "@@" || !strings.HasPrefix(fields[2], "+") {
		return 0, 0, false
	}
	startRaw, countRaw, hasCount := strings.Cut(fields[2][1:], ",")
	start, err := strconv.Atoi(startRaw)
	if err != nil || start < 0 {
		return 0, 0, false
	}
	count = 1
	if hasCount {
		if count, err = strconv.Atoi(countRaw); err != nil || count < 0 {
			return 0, 0, false
		}
	}
	return start, count, true
}

// filterChanged keeps only findings whose line is in the changed set.
func filterChanged(findings []Finding, changed map[int]bool) []Finding {
	if changed == nil {
		return nil
	}
	var out []Finding
	for _, f := range findings {
		if changed[f.Line] {
			out = append(out, f)
		}
	}
	return out
}

func sortFindings(items []Finding) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Path != items[j].Path {
			return items[i].Path < items[j].Path
		}
		return items[i].Line < items[j].Line
	})
}
