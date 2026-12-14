package audit

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Cross-file rules cannot be expressed as per-line patterns: duplicate-test
// needs the test names of every test file, missing-timeout needs to know
// whether a Playwright config already sets a global timeout. The walker
// collects the raw material while scanning and findings() turns it into
// waiver-aware findings after the walk.
type testOccurrence struct {
	path    string // slash-separated, relative to the audit dir
	line    int    // 1-based
	snippet string
}

type crossFileCollector struct {
	dupEnabled     bool
	timeoutEnabled bool
	// testNames maps a test name to every occurrence across files.
	testNames map[string][]testOccurrence
	// pwSpecs are Playwright spec files with test calls but no explicit
	// timeout anywhere in the file.
	pwSpecs []testOccurrence
	// pwConfigHasTimeout is set when any playwright.config.* sets timeout:.
	pwConfigHasTimeout bool
}

func newCrossFileCollector(disabled map[Rule]bool) *crossFileCollector {
	return &crossFileCollector{
		dupEnabled:     !disabled[RuleDuplicateTest],
		timeoutEnabled: !disabled[RuleMissingTimeout],
		testNames:      map[string][]testOccurrence{},
	}
}

var (
	// jsTestNameRes match test/it/describe titles in JS/TS test files. RE2 has
	// no backreferences, so each quote style is its own pattern.
	jsTestNameRes = []*regexp.Regexp{
		regexp.MustCompile(`\b(?:test|it|describe)\s*\(\s*"([^"\n]{1,200})"`),
		regexp.MustCompile(`\b(?:test|it|describe)\s*\(\s*'([^'\n]{1,200})'`),
		regexp.MustCompile("\\b(?:test|it|describe)\\s*\\(\\s*`([^`\\n]{1,200})`"),
	}
	// pyTestNameRe matches def test_...( in Python test files.
	pyTestNameRe = regexp.MustCompile(`^\s*(?:async\s+)?def\s+(test_\w+)\s*\(`)
	// goTestNameRe matches func TestXxx(t *testing.T) in Go test files.
	goTestNameRe = regexp.MustCompile(`^func\s+(Test\w+)\s*\(`)
	// pwImportRe marks a file as a Playwright spec.
	pwImportRe = regexp.MustCompile(`@playwright/test`)
	// pwTestCallRe matches the first test( / test.describe( call.
	pwTestCallRe = regexp.MustCompile(`\btest\s*(?:\.\s*describe)?\s*\(`)
	// pwTimeoutRe matches any explicit timeout mention (setTimeout, timeout:).
	pwTimeoutRe = regexp.MustCompile(`\bsetTimeout\b|\btimeout\s*:`)
)

// collect gathers cross-file material for one walked file. Files without any
// rules never reach here (the walker skips them before reading), which is
// fine: only test files and runner configs matter.
func (c *crossFileCollector) collect(relSlash string, data []byte) {
	lower := strings.ToLower(relSlash)
	decoded := string(decodeText(data))
	lines := splitLines([]byte(decoded))

	if c.dupEnabled {
		switch {
		case isJSTestFile(lower):
			// JS runner selection (--grep, -t, -k) is global across files.
			c.collectNames(relSlash, lines, jsTestNameRes, langJS, "")
		case isPyTestFile(lower):
			// pytest -k is global across files.
			c.collectNames(relSlash, lines, []*regexp.Regexp{pyTestNameRe}, langPython, "")
		case strings.HasSuffix(lower, "_test.go"):
			// Go test names are package-scoped: -run matches per package, so
			// only duplicates within the same directory shadow each other.
			c.collectNames(relSlash, lines, []*regexp.Regexp{goTestNameRe}, langGo, path.Dir(relSlash)+"/")
		}
	}

	if c.timeoutEnabled && (filepath.Ext(lower) == ".ts" || filepath.Ext(lower) == ".js" ||
		filepath.Ext(lower) == ".mts" || filepath.Ext(lower) == ".cts" ||
		filepath.Ext(lower) == ".mjs" || filepath.Ext(lower) == ".cjs") {
		base := filepath.Base(lower)
		if strings.HasPrefix(base, "playwright.config.") {
			if pwTimeoutRe.MatchString(decoded) {
				c.pwConfigHasTimeout = true
			}
			return
		}
		// A spec file without any explicit timeout and without a config-level
		// timeout is the finding candidate; the config check happens in
		// findings() because the config may be walked after the spec.
		if pwImportRe.MatchString(decoded) && pwTestCallRe.MatchString(decoded) && !pwTimeoutRe.MatchString(decoded) {
			for i, line := range lines {
				if pwTestCallRe.MatchString(line) {
					c.pwSpecs = append(c.pwSpecs, testOccurrence{
						path:    relSlash,
						line:    i + 1,
						snippet: truncateSnippet(strings.TrimSpace(line), 120),
					})
					break
				}
			}
		}
	}
}

// collectNames records every test-name match of the patterns in one file.
// scope prefixes the name (used to keep Go test names package-scoped);
// an empty scope compares names globally across files.
func (c *crossFileCollector) collectNames(relSlash string, lines []string, res []*regexp.Regexp, lang sourceLang, scope string) {
	_, noCommentLines := maskSource(strings.Join(lines, "\n"), lang)
	for i, line := range lines {
		target := line
		if i < len(noCommentLines) {
			target = noCommentLines[i]
		}
		for _, re := range res {
			for _, m := range re.FindAllStringSubmatch(target, -1) {
				name := strings.TrimSpace(m[len(m)-1])
				if name == "" {
					continue
				}
				c.testNames[scope+name] = append(c.testNames[scope+name], testOccurrence{
					path:    relSlash,
					line:    i + 1,
					snippet: truncateSnippet(strings.TrimSpace(line), 120),
				})
			}
		}
	}
}

// findings turns the collected material into waiver-aware findings. A name
// occurring in more than one file is a duplicate-test finding at every
// occurrence; a Playwright spec without any timeout is a missing-timeout
// finding unless some playwright.config.* sets a global timeout.
func (c *crossFileCollector) findings(dir string, today time.Time) (findings, waivers, optIns []Finding) {
	if c.dupEnabled {
		names := make([]string, 0, len(c.testNames))
		for name := range c.testNames {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			occs := c.testNames[name]
			files := map[string]bool{}
			for _, o := range occs {
				files[o.path] = true
			}
			if len(files) < 2 {
				continue
			}
			for _, o := range occs {
				f := Finding{
					Path:    o.path,
					Line:    o.line,
					Rule:    RuleDuplicateTest,
					Snippet: o.snippet,
				}
				f, bucket := c.withWaiverStatus(dir, f, today)
				switch bucket {
				case "waiver":
					waivers = append(waivers, f)
				case "optin":
					optIns = append(optIns, f)
				default:
					findings = append(findings, f)
				}
			}
		}
	}

	if c.timeoutEnabled && !c.pwConfigHasTimeout {
		for _, o := range c.pwSpecs {
			f := Finding{
				Path:    o.path,
				Line:    o.line,
				Rule:    RuleMissingTimeout,
				Snippet: o.snippet,
			}
			f, bucket := c.withWaiverStatus(dir, f, today)
			switch bucket {
			case "waiver":
				waivers = append(waivers, f)
			case "optin":
				optIns = append(optIns, f)
			default:
				findings = append(findings, f)
			}
		}
	}
	return findings, waivers, optIns
}

// filterChangedAcrossPaths applies the --since filter to findings that may
// span several files: each finding is kept when its own path has changed
// lines matching the finding's line (changed[0] means the whole file).
func filterChangedAcrossPaths(findings []Finding, changed map[string]map[int]bool) []Finding {
	if changed == nil || len(findings) == 0 {
		return findings
	}
	out := make([]Finding, 0, len(findings))
	for _, f := range findings {
		lines := changed[f.Path]
		if lines == nil {
			continue
		}
		if lines[0] || lines[f.Line] {
			out = append(out, f)
		}
	}
	return out
}

// withWaiverStatus re-reads the finding's file and applies the same adjacent
// waiver/opt-in classification scanFile uses, so cross-file rules honor
// qakit-waiver comments exactly like per-line rules.
func (c *crossFileCollector) withWaiverStatus(dir string, f Finding, today time.Time) (Finding, string) {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Path)))
	if err != nil {
		f.Status = StatusUnwaived
		return f, "finding"
	}
	decoded := string(decodeText(data))
	lines := splitLines([]byte(decoded))
	lang := langForFile(f.Path)
	_, noCommentLines := maskSource(decoded, lang)
	i := f.Line - 1
	if i < 0 || i >= len(lines) {
		f.Status = StatusUnwaived
		return f, "finding"
	}
	w, found := findAdjacentWaiver(lines, noCommentLines, i, lang)
	if !found {
		f.Status = StatusUnwaived
		return f, "finding"
	}
	f.Waiver = w
	if w.OptIn {
		if evaluateOptIn(w, f.Rule, noCommentLines) == StatusOptIn {
			f.Status = StatusOptIn
			return f, "optin"
		}
		f.Status = StatusInvalidWaiver
		return f, "finding"
	}
	f.Status = evaluateWaiver(w, today)
	if f.Status == StatusWaived {
		return f, "waiver"
	}
	return f, "finding"
}
