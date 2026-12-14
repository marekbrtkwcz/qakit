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
	pyramidJSCaseRe   = regexp.MustCompile(`\b(?:test|it)\s*(?:\.\s*each\s*\([^)]*\))?\s*\(`)
	pyramidPyCaseRe   = regexp.MustCompile(`(?m)^\s*(?:async\s+)?def\s+test_\w+\s*\(`)
	pyramidGoCaseRe   = regexp.MustCompile(`(?m)^func\s+Test\w+\s*\(`)
	pyramidJavaCaseRe = regexp.MustCompile(`(?m)@Test\b`)
	pyramidCSCaseRe   = regexp.MustCompile(`(?m)\[(?:Fact|Theory|Test)\b`)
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
			return walkErr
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
		if !isTraceTestFile(relSlash) && !isPerfFile(relSlash) {
			return nil
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		content := string(data)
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

func classifyTestLayer(relSlash, content string) string {
	lower := strings.ToLower(relSlash)
	switch {
	case isPerfFile(lower) || strings.Contains(lower, "load") && strings.Contains(lower, "k6"):
		return "perf"
	case strings.Contains(lower, "e2e") || strings.Contains(lower, "playwright") || strings.Contains(lower, "cypress") ||
		strings.Contains(content, "@playwright/test") || strings.Contains(content, "playwright.sync_api") || strings.Contains(content, "playwright.async_api"):
		return "e2e"
	case strings.Contains(lower, "api") || strings.Contains(lower, "integration") || strings.Contains(lower, "contract") ||
		strings.Contains(lower, "pact") || strings.Contains(lower, "security"):
		return "api"
	default:
		return "unit"
	}
}

func countPyramidCases(relSlash, content string) int {
	lower := strings.ToLower(relSlash)
	switch {
	case strings.HasSuffix(lower, "_test.go"):
		return len(pyramidGoCaseRe.FindAllStringIndex(content, -1))
	case strings.HasSuffix(lower, ".py"):
		return len(pyramidPyCaseRe.FindAllStringIndex(content, -1))
	case strings.HasSuffix(lower, ".java"):
		return len(pyramidJavaCaseRe.FindAllStringIndex(content, -1))
	case strings.HasSuffix(lower, ".cs"):
		return len(pyramidCSCaseRe.FindAllStringIndex(content, -1))
	case isPerfFile(lower):
		return 1
	default:
		return len(pyramidJSCaseRe.FindAllStringIndex(content, -1))
	}
}
