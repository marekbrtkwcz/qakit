package engine

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// PyramidLayer holds static file and test-case counts for one test-pyramid layer.
type PyramidLayer struct {
	Layer string  `json:"layer"` // unit | api | e2e | perf
	Files int     `json:"files"`
	Cases int     `json:"cases"`
	Pct   float64 `json:"pct"`
}

// PyramidSummary summarizes test distribution across pyramid layers so teams
// can spot an inverted pyramid ("ice-cream cone") early.
type PyramidSummary struct {
	TotalFiles      int            `json:"totalFiles"`
	TotalCases      int            `json:"totalCases"`
	Layers          []PyramidLayer `json:"layers"`
	InvertedPyramid bool           `json:"invertedPyramid"`
	Warning         string         `json:"warning,omitempty"`
}

var (
	// JS: test(/it( optionally chained with .only/.skip/.each(...). Matches are
	// post-filtered so method calls like /re/.test( and words inside comments
	// (comments are stripped first) are not counted.
	pyramidJSCaseRe      = regexp.MustCompile(`\b(?:test|it)\s*(?:\.\s*(?:only|skip|each\s*\([^)]*\)))?\s*\(`)
	pyramidJSBlockCmtRe  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	pyramidJSLineCmtRe   = regexp.MustCompile(`(?m)(^|[ \t])//[^\n]*`)
	pyramidPyCaseRe      = regexp.MustCompile(`(?m)^\s*(?:async\s+)?def\s+test_\w+\s*\(`)
	pyramidGoCaseRe      = regexp.MustCompile(`(?m)^func\s+(Test\w+)\s*\(`)
	pyramidJavaCaseRe    = regexp.MustCompile(`(?m)@(?:ParameterizedTest|Test)\b`)
	pyramidCSCaseRe      = regexp.MustCompile(`(?m)\[(?:Fact|Theory|TestMethod|Test)\b`)
	pyramidFeatureCaseRe = regexp.MustCompile(`(?im)^\s*Scenario(?:\s+Outline)?\s*:`)
	// A non-test-named .ts/.js file under perf//k6/ only counts as a perf test
	// when it is a runnable k6 script, not production code (e.g. perf/metrics.ts).
	pyramidPerfScriptRe = regexp.MustCompile(`(?m)^\s*(?:import\s+[^;]*?\bfrom\s+["']k6(?:/[^"']*)?["']|export\s+default\s+(?:async\s+)?function)`)
)

// AnalyzePyramid walks dir and classifies test files into unit, api, e2e, and
// perf layers, counting test definitions per layer.
func AnalyzePyramid(dir string) (PyramidSummary, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	info, err := os.Stat(dir)
	if err != nil {
		return PyramidSummary{}, fmt.Errorf("stat target dir %s: %w", dir, err)
	}
	if !info.IsDir() {
		return PyramidSummary{}, fmt.Errorf("target path %s is not a directory", dir)
	}

	layers := map[string]*PyramidLayer{
		"unit": {Layer: "unit"},
		"api":  {Layer: "api"},
		"e2e":  {Layer: "e2e"},
		"perf": {Layer: "perf"},
	}

	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			// One unreadable directory must not break the whole report
			// (including the history part): skip it and keep walking.
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != dir && traceSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		isTest := isTraceTestFile(relSlash)
		if !isTest && !isPerfFile(relSlash) {
			return nil
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			// Same policy as trace: an unreadable test file is an error, not a silent skip.
			return fmt.Errorf("read test file %s: %w", relSlash, rerr)
		}
		content := string(data)
		if !isTest && !pyramidPerfScriptRe.MatchString(content) {
			// Production code living under perf//k6/ is not a perf test.
			return nil
		}
		layer := classifyTestLayer(relSlash, content)
		cases := countPyramidCases(relSlash, content)
		l := layers[layer]
		l.Files++
		l.Cases += cases
		return nil
	})
	if err != nil {
		return PyramidSummary{}, err
	}

	order := []string{"unit", "api", "e2e", "perf"}
	res := PyramidSummary{Layers: make([]PyramidLayer, 0, len(order))}
	for _, name := range order {
		l := layers[name]
		res.TotalFiles += l.Files
		res.TotalCases += l.Cases
	}
	for _, name := range order {
		l := *layers[name]
		if res.TotalCases > 0 {
			l.Pct = math.Round((float64(l.Cases)/float64(res.TotalCases))*1000) / 10
		}
		res.Layers = append(res.Layers, l)
	}
	if layers["e2e"].Cases > layers["unit"].Cases && layers["e2e"].Cases >= 5 {
		res.InvertedPyramid = true
		res.Warning = fmt.Sprintf("inverted test pyramid detected: %d e2e case(s) outnumber %d unit case(s)", layers["e2e"].Cases, layers["unit"].Cases)
	}
	return res, nil
}

func isPerfFile(relSlash string) bool {
	lower := strings.ToLower(relSlash)
	return (strings.Contains(lower, "/k6/") || strings.HasPrefix(lower, "k6/") ||
		strings.Contains(lower, "/perf/") || strings.HasPrefix(lower, "perf/")) &&
		(strings.HasSuffix(lower, ".ts") || strings.HasSuffix(lower, ".js"))
}

// pathHasToken reports whether token appears in the path as a whole word:
// delimited by the start/end of the path or by a non-alphanumeric character
// (so "capitalize" does not match "api", but "tests/api" and "tests-e2e" do).
func pathHasToken(lower, token string) bool {
	idx := strings.Index(lower, token)
	for idx >= 0 {
		beforeOK := idx == 0 || !isAlnumByte(lower[idx-1])
		after := idx + len(token)
		afterOK := after >= len(lower) || !isAlnumByte(lower[after])
		if beforeOK && afterOK {
			return true
		}
		next := strings.Index(lower[idx+1:], token)
		if next < 0 {
			return false
		}
		idx += 1 + next
	}
	return false
}

func isAlnumByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

func classifyTestLayer(relSlash, content string) string {
	lower := strings.ToLower(relSlash)
	switch {
	case isPerfFile(lower) || pathHasToken(lower, "load") && pathHasToken(lower, "k6"):
		return "perf"
	// Path-based markers win over content: a Playwright API test (request
	// fixture from @playwright/test) under tests/api/ is api, not e2e.
	case pathHasToken(lower, "e2e") || pathHasToken(lower, "playwright") || pathHasToken(lower, "cypress"):
		return "e2e"
	case pathHasToken(lower, "api") || pathHasToken(lower, "integration") || pathHasToken(lower, "contract") || pathHasToken(lower, "pact") || pathHasToken(lower, "security"):
		return "api"
	}
	if strings.Contains(content, "@playwright/test") || strings.Contains(content, "playwright.sync_api") || strings.Contains(content, "playwright.async_api") {
		return "e2e"
	}
	return "unit"
}

func stripJSComments(src string) string {
	src = pyramidJSBlockCmtRe.ReplaceAllString(src, "")
	return pyramidJSLineCmtRe.ReplaceAllString(src, "$1")
}

func countJSCases(content string) int {
	src := stripJSComments(content)
	n := 0
	for _, m := range pyramidJSCaseRe.FindAllStringIndex(src, -1) {
		// Skip method calls such as /re/.test(str).
		if m[0] > 0 && src[m[0]-1] == '.' {
			continue
		}
		n++
	}
	return n
}

func countGoCases(content string) int {
	n := 0
	for _, m := range pyramidGoCaseRe.FindAllStringSubmatch(content, -1) {
		if m[1] == "TestMain" { // TestMain is the test harness entry point, not a test
			continue
		}
		n++
	}
	return n
}

func countPyramidCases(relSlash, content string) int {
	lower := strings.ToLower(relSlash)
	switch {
	case strings.HasSuffix(lower, "_test.go"):
		return countGoCases(content)
	case strings.HasSuffix(lower, ".py"):
		return len(pyramidPyCaseRe.FindAllStringIndex(content, -1))
	case strings.HasSuffix(lower, ".java"):
		return len(pyramidJavaCaseRe.FindAllStringIndex(content, -1))
	case strings.HasSuffix(lower, ".cs"):
		return len(pyramidCSCaseRe.FindAllStringIndex(content, -1))
	case strings.HasSuffix(lower, ".feature"):
		return len(pyramidFeatureCaseRe.FindAllStringIndex(content, -1))
	case isPerfFile(lower) && !isTraceTestFile(lower):
		// A k6/perf script counts as one scenario.
		return 1
	default:
		return countJSCases(content)
	}
}
