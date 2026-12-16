package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	pyFailUnderRe      = regexp.MustCompile(`(?m)^\s*fail_under\s*=\s*(\d+(?:\.\d+)?)`)
	jsCoverageBlockRe  = regexp.MustCompile(`(?s)(?:coverageThreshold|thresholds)\s*:\s*\{`)
	jsThresholdFieldRe = regexp.MustCompile(`["']?(lines|branches|functions|statements)["']?\s*:\s*(\d+(?:\.\d+)?)`)
	jsTestDefRe        = regexp.MustCompile(`\b(?:test|it)\s*(?:\.\s*each\s*\([^)]*\))?\s*\(`)
	pyTestDefRe        = regexp.MustCompile(`^\s*(?:async\s+)?def\s+test_\w+\s*\(`)
	goTestDefRe        = regexp.MustCompile(`^func\s+Test\w+\s*\(`)
)

// runRatchet compares coverage thresholds, baseline debt count, and waiver
// count in dir against baseRef (default "HEAD", or merge-base(since, HEAD)
// when since is set). Any regression is returned as a RuleRatchetRegression
// finding so the audit fails deterministically regardless of client hooks.
func runRatchet(dir, since string, excludes []string, baselinePath string, currentWaivers int, today time.Time) ([]Finding, error) {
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
			subcmd := gitSubcommand(args)
			if msg := strings.TrimSpace(stderr.String()); msg != "" {
				return nil, fmt.Errorf("git %s: %w: %s", subcmd, err, msg)
			}
			return nil, fmt.Errorf("git %s: %w", subcmd, err)
		}
		return out, nil
	}

	var baseRef string
	if strings.TrimSpace(since) != "" {
		if strings.HasPrefix(since, "-") {
			return nil, fmt.Errorf("refusing unsafe --since value %q: ref must not start with '-'", since)
		}
		commitOut, err := git("rev-parse", "--verify", "--quiet", "--end-of-options", since+"^{commit}")
		if err != nil {
			return nil, fmt.Errorf("ratchet base %q not found: %w", since, err)
		}
		baseOut, err := git("merge-base", "--end-of-options", strings.TrimSpace(string(commitOut)), "HEAD")
		if err != nil {
			return nil, fmt.Errorf("no merge base between %q and HEAD: %w", since, err)
		}
		baseRef = strings.TrimSpace(string(baseOut))
	} else {
		headOut, err := git("rev-parse", "--verify", "--quiet", "HEAD")
		if err != nil {
			return nil, fmt.Errorf("ratchet requires a git repository with at least one commit: %w", err)
		}
		baseRef = strings.TrimSpace(string(headOut))
	}

	var findings []Finding

	// 1. Coverage thresholds ratchet on tracked config files.
	trackedOut, err := git("ls-tree", "-r", "--name-only", baseRef)
	if err != nil {
		return nil, err
	}
	for _, rel := range strings.Split(strings.TrimSpace(string(trackedOut)), "\n") {
		rel = strings.TrimSpace(rel)
		if rel == "" || !isCoverageConfigFile(strings.ToLower(rel)) || isExcluded(rel, path.Base(rel), excludes) {
			continue
		}
		baseData, err := git("show", baseRef+":"+rel)
		if err != nil {
			continue
		}
		baseThresholds := extractCoverageThresholds(rel, baseData)
		if len(baseThresholds) == 0 {
			continue
		}
		curData, readErr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if readErr != nil {
			// File was deleted: every threshold in it was removed.
			for metric, prev := range baseThresholds {
				findings = append(findings, Finding{
					Path:    rel,
					Line:    1,
					Rule:    RuleRatchetRegression,
					Status:  StatusUnwaived,
					Snippet: fmt.Sprintf("ratchet: %s coverage threshold %g removed (file deleted)", metric, prev),
				})
			}
			continue
		}
		curThresholds := extractCoverageThresholds(rel, curData)
		for metric, prev := range baseThresholds {
			cur, ok := curThresholds[metric]
			if !ok {
				findings = append(findings, Finding{
					Path:    rel,
					Line:    1,
					Rule:    RuleRatchetRegression,
					Status:  StatusUnwaived,
					Snippet: fmt.Sprintf("ratchet: %s coverage threshold %g was removed", metric, prev),
				})
				continue
			}
			if cur < prev {
				findings = append(findings, Finding{
					Path:    rel,
					Line:    thresholdLineNumber(curData, metric),
					Rule:    RuleRatchetRegression,
					Status:  StatusUnwaived,
					Snippet: fmt.Sprintf("ratchet: %s coverage threshold lowered from %g to %g", metric, prev, cur),
				})
			}
		}
	}

	// 2. Audit baseline count ratchet (baseline may only shrink, never grow).
	resolvedBaseline := ResolveBaselinePath(dir, baselinePath)
	relBaseline := BaselineFileName
	if r, rerr := filepath.Rel(dir, resolvedBaseline); rerr == nil && !strings.HasPrefix(r, "..") {
		relBaseline = filepath.ToSlash(r)
	}
	if baseBaselineRaw, err := git("show", baseRef+":"+relBaseline); err == nil {
		baseCount := baselineTotalCount(baseBaselineRaw)
		if curBaselineRaw, readErr := os.ReadFile(resolvedBaseline); readErr == nil {
			curCount := baselineTotalCount(curBaselineRaw)
			if curCount > baseCount {
				findings = append(findings, Finding{
					Path:    relBaseline,
					Line:    1,
					Rule:    RuleRatchetRegression,
					Status:  StatusUnwaived,
					Snippet: fmt.Sprintf("ratchet: audit baseline debt grew from %d to %d entries", baseCount, curCount),
				})
			}
		}
	}

	// 3. Flaky-gate quarantine ratchet: entries may only be removed, and an
	// existing entry's expires date may never be pushed later. A missing file
	// at the base counts as zero entries, so creating one is a regression too.
	if curRaw, readErr := os.ReadFile(filepath.Join(dir, quarantineFileName)); readErr == nil {
		var baseRaw []byte
		if raw, err := git("show", baseRef+":"+quarantineFileName); err == nil {
			baseRaw = raw
		}
		findings = append(findings, quarantineRegressions(baseRaw, curRaw)...)
	}

	// 4. Active waiver count ratchet.
	baseWaivers := countWaiversAtRef(ctx, dir, baseRef, excludes, today)
	if currentWaivers > baseWaivers {
		findings = append(findings, Finding{
			Path:    ".",
			Line:    1,
			Rule:    RuleRatchetRegression,
			Status:  StatusUnwaived,
			Snippet: fmt.Sprintf("ratchet: active qakit-waiver count grew from %d to %d", baseWaivers, currentWaivers),
		})
	}

	// 5. Test-count ratchet: prevent silently deleting tests from modified or
	// deleted test files relative to baseRef.
	if diffOut, derr := git("diff", "--name-only", baseRef); derr == nil {
		for _, rel := range strings.Split(strings.TrimSpace(string(diffOut)), "\n") {
			rel = strings.TrimSpace(rel)
			if rel == "" || skippedAtRef(rel, excludes) || !isRatchetTestFile(rel) {
				continue
			}
			baseData, serr := git("show", baseRef+":./"+rel)
			if serr != nil || isBinary(baseData) {
				continue
			}
			baseTests := countTestsInSource(rel, baseData)
			if baseTests == 0 {
				continue
			}
			curTests := 0
			if curData, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))); rerr == nil && !isBinary(curData) {
				curTests = countTestsInSource(rel, curData)
			}
			if curTests < baseTests {
				findings = append(findings, Finding{
					Path:    rel,
					Line:    1,
					Rule:    RuleRatchetRegression,
					Status:  StatusUnwaived,
					Snippet: fmt.Sprintf("ratchet: test count dropped from %d to %d", baseTests, curTests),
				})
			}
		}
	}

	// 6. audit.disable ratchet: adding a new disabled rule to .qakit.json
	// relative to baseRef is a regression (removing one is allowed).
	if curManifestRaw, rerr := os.ReadFile(filepath.Join(dir, ".qakit.json")); rerr == nil {
		var baseManifestRaw []byte
		if raw, gerr := git("show", baseRef+":.qakit.json"); gerr == nil {
			baseManifestRaw = raw
		}
		findings = append(findings, auditDisableRegressions(baseManifestRaw, curManifestRaw)...)
	}

	return findings, nil
}

func auditDisableRegressions(baseRaw, curRaw []byte) []Finding {
	extract := func(raw []byte) map[string]bool {
		out := map[string]bool{}
		if len(raw) == 0 {
			return out
		}
		var doc struct {
			Audit *struct {
				Disable []string `json:"disable"`
			} `json:"audit"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil || doc.Audit == nil {
			return out
		}
		for _, r := range doc.Audit.Disable {
			norm := strings.ToLower(strings.TrimSpace(r))
			if norm != "" {
				out[norm] = true
			}
		}
		return out
	}
	baseSet := extract(baseRaw)
	curSet := extract(curRaw)
	var added []string
	for r := range curSet {
		if !baseSet[r] {
			added = append(added, r)
		}
	}
	sort.Strings(added)
	var out []Finding
	for _, r := range added {
		out = append(out, Finding{
			Path:    ".qakit.json",
			Line:    1,
			Rule:    RuleRatchetRegression,
			Status:  StatusUnwaived,
			Snippet: fmt.Sprintf("ratchet: audit.disable added rule %q", r),
		})
	}
	return out
}

func isRatchetTestFile(relSlash string) bool {
	lower := strings.ToLower(relSlash)
	return isJSTestFile(lower) || isPyTestFile(lower) || strings.HasSuffix(lower, "_test.go") ||
		isJavaTestFile(lower) || isCSharpTestFile(lower)
}

func countTestsInSource(relSlash string, data []byte) int {
	decoded := decodeText(data)
	lang := langForFile(relSlash)
	codeLines, _ := maskSource(string(decoded), lang)
	count := 0
	for _, line := range codeLines {
		switch lang {
		case langJS:
			count += len(jsTestDefRe.FindAllStringIndex(line, -1))
		case langPython:
			if pyTestDefRe.MatchString(line) {
				count++
			}
		case langGo:
			if goTestDefRe.MatchString(line) {
				count++
			}
		case langJava:
			if javaTestAttrRe.MatchString(line) {
				count++
			}
		case langCSharp:
			if csTestAttrRe.MatchString(line) {
				count++
			}
		}
	}
	return count
}

func isCoverageConfigFile(lower string) bool {
	base := path.Base(lower)
	switch base {
	case "pyproject.toml", "setup.cfg", ".coveragerc", "package.json":
		return true
	}
	return strings.HasPrefix(base, "vitest.config.") || strings.HasPrefix(base, "jest.config.")
}

func extractCoverageThresholds(relSlash string, data []byte) map[string]float64 {
	out := map[string]float64{}
	lower := strings.ToLower(path.Base(relSlash))
	text := string(data)

	if lower == "pyproject.toml" || lower == "setup.cfg" || lower == ".coveragerc" {
		if m := pyFailUnderRe.FindStringSubmatch(text); len(m) == 2 {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				out["fail_under"] = v
			}
		}
		return out
	}

	// JS/TS config or package.json: look for coverageThreshold / thresholds block.
	loc := jsCoverageBlockRe.FindStringIndex(text)
	if loc == nil {
		return out
	}
	// Scan up to the matching closing brace (depth-tracked) so unrelated fields don't match.
	start := loc[1] - 1
	depth := 0
	end := len(text)
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = i + 1
				i = len(text)
			}
		}
	}
	block := text[start:end]
	for _, m := range jsThresholdFieldRe.FindAllStringSubmatch(block, -1) {
		if v, err := strconv.ParseFloat(m[2], 64); err == nil {
			out[m[1]] = v
		}
	}
	return out
}

func thresholdLineNumber(data []byte, metric string) int {
	needle := metric
	for idx, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, needle) {
			return idx + 1
		}
	}
	return 1
}

func baselineTotalCount(raw []byte) int {
	var b Baseline
	if err := json.Unmarshal(raw, &b); err != nil {
		return 0
	}
	total := 0
	for _, e := range b.Entries {
		if e.Count > 0 {
			total += e.Count
		} else {
			total++
		}
	}
	return total
}

// countWaiversAtRef returns the number of active waivers in the tree at ref,
// measured exactly like the working-tree count: the same skip directories,
// excludes, per-file rules, and scanFile waiver parsing. A raw text count of
// "qakit-waiver:" would also match strings, docs, and expired or invalid
// waivers, inflating the base and letting new waivers through unnoticed.
// Errors (for example a ref without the files) count as zero.
func countWaiversAtRef(ctx context.Context, dir, ref string, excludes []string, today time.Time) int {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "-c", "core.quotePath=false", "grep", "-l", "-z", "-i", "-F", "qakit-waiver:", ref)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	prefix := ref + ":"
	count := 0
	for _, entry := range strings.Split(string(out), "\x00") {
		rel, ok := strings.CutPrefix(entry, prefix)
		if !ok || rel == "" || skippedAtRef(rel, excludes) {
			continue
		}
		rules := rulesForFile(rel)
		if len(rules) == 0 {
			continue
		}
		show := exec.CommandContext(ctx, "git", "-C", dir, "show", ref+":./"+rel)
		show.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		data, err := show.Output()
		if err != nil || isBinary(data) {
			continue
		}
		_, waivers, _ := scanFile(rel, data, rules, today)
		count += len(waivers)
	}
	return count
}

// skippedAtRef mirrors the working-tree walk: a file is skipped when any
// parent directory is a default skip directory or excluded, or when the file
// itself is excluded.
func skippedAtRef(rel string, excludes []string) bool {
	parts := strings.Split(rel, "/")
	for i := 0; i < len(parts)-1; i++ {
		if defaultSkipDirs[parts[i]] || isExcluded(strings.Join(parts[:i+1], "/"), parts[i], excludes) {
			return true
		}
	}
	return isExcluded(rel, path.Base(rel), excludes)
}

// quarantineFileName mirrors verify.QuarantineFileName (the audit package must
// not import verify).
const quarantineFileName = ".qakit.quarantine.json"

type quarantineDoc struct {
	Entries []struct {
		Gate    string `json:"gate"`
		Expires string `json:"expires"`
	} `json:"entries"`
}

// quarantineRegressions compares .qakit.quarantine.json at the ratchet base
// (baseRaw, nil when absent) with the working tree (curRaw).
func quarantineRegressions(baseRaw, curRaw []byte) []Finding {
	var base, cur quarantineDoc
	if len(baseRaw) > 0 {
		_ = json.Unmarshal(baseRaw, &base) // malformed base: treat as empty
	}
	if err := json.Unmarshal(curRaw, &cur); err != nil {
		return nil // verify reports malformed quarantine files
	}
	finding := func(msg string) Finding {
		return Finding{Path: quarantineFileName, Line: 1, Rule: RuleRatchetRegression, Status: StatusUnwaived, Snippet: "ratchet: " + msg}
	}
	var out []Finding
	if len(cur.Entries) > len(base.Entries) {
		out = append(out, finding(fmt.Sprintf("quarantined gate count grew from %d to %d", len(base.Entries), len(cur.Entries))))
	}
	baseExpiry := make(map[string]string, len(base.Entries))
	for _, e := range base.Entries {
		baseExpiry[strings.TrimSpace(e.Gate)] = strings.TrimSpace(e.Expires)
	}
	for _, e := range cur.Entries {
		gate := strings.TrimSpace(e.Gate)
		prev, ok := baseExpiry[gate]
		// YYYY-MM-DD compares correctly as a string.
		if ok && strings.TrimSpace(e.Expires) > prev {
			out = append(out, finding(fmt.Sprintf("quarantine for gate %q extended from %s to %s", gate, prev, strings.TrimSpace(e.Expires))))
		}
	}
	return out
}
