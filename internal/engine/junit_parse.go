package engine

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// FlakyTestCase identifies a single test case that both passed and failed
// across the analyzed JUnit XML reports.
type FlakyTestCase struct {
	ID             string  `json:"id"`
	Passes         int     `json:"passes"`
	Failures       int     `json:"failures"`
	Total          int     `json:"total"`
	MaxDurationSec float64 `json:"maxDurationSec,omitempty"`
	LastError      string  `json:"lastError,omitempty"`
}

// SlowTestCase summarizes execution latency for one test case across JUnit XML reports.
type SlowTestCase struct {
	ID             string  `json:"id"`
	Runs           int     `json:"runs"`
	MaxDurationSec float64 `json:"maxDurationSec"`
	AvgDurationSec float64 `json:"avgDurationSec"`
}

// JUnitAnalysis aggregates per-test-case flakiness and latency across one or
// more JUnit XML files (Playwright, pytest, Vitest, Go gotestsum, JUnit 5).
type JUnitAnalysis struct {
	Files        []string        `json:"files"`
	TotalCases   int             `json:"totalCases"`
	UniqueCases  int             `json:"uniqueCases"`
	FlakyCases   []FlakyTestCase `json:"flakyCases,omitempty"`
	SlowestCases []SlowTestCase  `json:"slowestCases,omitempty"`
}

type junitTestSuites struct {
	Suites []junitTestSuite `xml:"testsuite"`
}

type junitTestSuite struct {
	Name      string           `xml:"name,attr"`
	Timestamp string           `xml:"timestamp,attr"`
	Suites    []junitTestSuite `xml:"testsuite"`
	Cases     []junitTestCase  `xml:"testcase"`
}

type junitTestCase struct {
	ClassName string          `xml:"classname,attr"`
	Name      string          `xml:"name,attr"`
	Time      string          `xml:"time,attr"`
	Failure   *junitIssueNode `xml:"failure"`
	Error     *junitIssueNode `xml:"error"`
	Skipped   *junitIssueNode `xml:"skipped"`
	// SuiteTimestamp carries the owning testsuite's timestamp attr (not XML-
	// decoded itself) so Allure export can place the case on a real timeline.
	SuiteTimestamp string `xml:"-"`
}

type junitIssueNode struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

// AnalyzeJUnit parses one or more JUnit XML files (or directories containing
// *.xml files) and reports flaky test cases (both passed and failed across runs)
// along with the top 10 slowest test cases.
func AnalyzeJUnit(paths []string) (JUnitAnalysis, error) {
	files, err := expandJUnitPaths(paths)
	if err != nil {
		return JUnitAnalysis{}, err
	}
	if len(files) == 0 {
		return JUnitAnalysis{}, fmt.Errorf("no JUnit XML files found in %v", paths)
	}

	type acc struct {
		passes   int
		failures int
		total    int
		sumSec   float64
		maxSec   float64
		lastErr  string
	}
	byID := map[string]*acc{}
	totalCases := 0

	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return JUnitAnalysis{}, fmt.Errorf("read JUnit XML %s: %w", f, err)
		}
		cases, err := parseJUnitBytes(raw)
		if err != nil {
			return JUnitAnalysis{}, fmt.Errorf("parse JUnit XML %s: %w", f, err)
		}
		for _, tc := range cases {
			totalCases++
			id := formatTestCaseID(tc.ClassName, tc.Name)
			a := byID[id]
			if a == nil {
				a = &acc{}
				byID[id] = a
			}
			a.total++
			dur := parseDurationSec(tc.Time)
			a.sumSec += dur
			if dur > a.maxSec {
				a.maxSec = dur
			}
			switch {
			case tc.Skipped != nil:
				// Skipped test cases count toward total executions, not pass/fail flake.
			case tc.Failure != nil || tc.Error != nil:
				a.failures++
				if tc.Failure != nil {
					a.lastErr = firstNonEmpty(tc.Failure.Message, tc.Failure.Body)
				} else if tc.Error != nil {
					a.lastErr = firstNonEmpty(tc.Error.Message, tc.Error.Body)
				}
			default:
				a.passes++
			}
		}
	}

	res := JUnitAnalysis{
		Files:       files,
		TotalCases:  totalCases,
		UniqueCases: len(byID),
	}

	var slow []SlowTestCase
	for id, a := range byID {
		if a.passes > 0 && a.failures > 0 {
			res.FlakyCases = append(res.FlakyCases, FlakyTestCase{
				ID:             id,
				Passes:         a.passes,
				Failures:       a.failures,
				Total:          a.total,
				MaxDurationSec: round3(a.maxSec),
				LastError:      truncateJUnitErr(a.lastErr, 160),
			})
		}
		if a.maxSec > 0 {
			slow = append(slow, SlowTestCase{
				ID:             id,
				Runs:           a.total,
				MaxDurationSec: round3(a.maxSec),
				AvgDurationSec: round3(a.sumSec / float64(a.total)),
			})
		}
	}

	sort.Slice(res.FlakyCases, func(i, j int) bool {
		if res.FlakyCases[i].Failures != res.FlakyCases[j].Failures {
			return res.FlakyCases[i].Failures > res.FlakyCases[j].Failures
		}
		return res.FlakyCases[i].ID < res.FlakyCases[j].ID
	})

	sort.Slice(slow, func(i, j int) bool {
		if slow[i].MaxDurationSec != slow[j].MaxDurationSec {
			return slow[i].MaxDurationSec > slow[j].MaxDurationSec
		}
		return slow[i].ID < slow[j].ID
	})
	if len(slow) > 10 {
		slow = slow[:10]
	}
	res.SlowestCases = slow

	return res, nil
}

func expandJUnitPaths(paths []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("stat JUnit path %s: %w", p, err)
		}
		if info.IsDir() {
			entries, err := os.ReadDir(p)
			if err != nil {
				return nil, fmt.Errorf("read JUnit directory %s: %w", p, err)
			}
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".xml") {
					continue
				}
				full := filepath.Join(p, e.Name())
				if !seen[full] {
					seen[full] = true
					out = append(out, full)
				}
			}
			continue
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

func parseJUnitBytes(data []byte) ([]junitTestCase, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("empty XML document")
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "testsuites":
			var root junitTestSuites
			if err := dec.DecodeElement(&root, &se); err != nil {
				return nil, err
			}
			var cases []junitTestCase
			for _, s := range root.Suites {
				collectSuiteCases(s, &cases)
			}
			return cases, nil
		case "testsuite":
			var suite junitTestSuite
			if err := dec.DecodeElement(&suite, &se); err != nil {
				return nil, err
			}
			var cases []junitTestCase
			collectSuiteCases(suite, &cases)
			return cases, nil
		default:
			return nil, fmt.Errorf("unexpected root element <%s> (expected <testsuites> or <testsuite>)", se.Name.Local)
		}
	}
}

func collectSuiteCases(suite junitTestSuite, out *[]junitTestCase) {
	for _, tc := range suite.Cases {
		if strings.TrimSpace(tc.ClassName) == "" && strings.TrimSpace(suite.Name) != "" {
			tc.ClassName = suite.Name
		}
		tc.SuiteTimestamp = suite.Timestamp
		*out = append(*out, tc)
	}
	for _, child := range suite.Suites {
		collectSuiteCases(child, out)
	}
}

func formatTestCaseID(className, name string) string {
	c := strings.TrimSpace(className)
	n := strings.TrimSpace(name)
	if c == "" {
		return n
	}
	if n == "" {
		return c
	}
	return c + " > " + n
}

func parseDurationSec(raw string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func firstNonEmpty(a, b string) string {
	if s := strings.TrimSpace(a); s != "" {
		return s
	}
	return strings.TrimSpace(b)
}

func truncateJUnitErr(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}
