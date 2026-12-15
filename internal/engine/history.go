package engine

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/engine/dirlock"
)

const (
	// HistoryDirName is the repository-local directory for opt-in qakit telemetry.
	HistoryDirName = ".qakit"
	// HistoryFileName is the JSONL file storing local verify/audit/check run history.
	HistoryFileName = "history.jsonl"
	// DefaultReportWindow is the default number of recent runs aggregated by Report.
	DefaultReportWindow = 20
)

// HistoryFilePath returns the repository-local telemetry log path.
func HistoryFilePath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	return filepath.Join(dir, HistoryDirName, HistoryFileName)
}

// HistoryEntry records one local CLI run of verify, audit, or check.
// No network calls are ever made; entries live solely in <repo>/.qakit/history.jsonl.
type HistoryEntry struct {
	Timestamp        string           `json:"timestamp"`
	Command          string           `json:"command"` // verify | audit | check
	Passed           bool             `json:"passed"`
	Preset           string           `json:"preset,omitempty"`
	FailedGates      []string         `json:"failedGates,omitempty"`
	FlakyGates       []string         `json:"flakyGates,omitempty"`
	QuarantinedGates []string         `json:"quarantinedGates,omitempty"`
	AuditFindings    int              `json:"auditFindings,omitempty"`
	Waived           int              `json:"waived,omitempty"`
	Expired          int              `json:"expired,omitempty"`
	DurationMs       int64            `json:"durationMs,omitempty"`
	GateDurationsMs  map[string]int64 `json:"gateDurationsMs,omitempty"`
}

// ShouldRecordHistory reports whether a CLI command should append to
// <dir>/.qakit/history.jsonl: true when the user explicitly passed --record
// OR when the history file already exists in dir (opt-in once, keep recording).
func ShouldRecordHistory(dir string, explicit bool) bool {
	if explicit {
		return true
	}
	info, err := os.Stat(HistoryFilePath(dir))
	return err == nil && !info.IsDir()
}

// AppendHistory appends a single JSONL line to <dir>/.qakit/history.jsonl.
func AppendHistory(dir string, entry HistoryEntry) error {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	if strings.TrimSpace(entry.Timestamp) == "" {
		entry.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal history entry: %w", err)
	}
	data = append(data, '\n')

	dirlock.MaybePrune()
	unlock := dirlock.Lock(dir)
	defer unlock()

	path := HistoryFilePath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create %s directory: %w", HistoryDirName, err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return fmt.Errorf("write %s: %w", path, writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

// RecordVerifyHistory appends a verify run summary to <dir>/.qakit/history.jsonl.
func RecordVerifyHistory(dir string, res VerifyResult) error {
	var totalMs int64
	failedSeen := map[string]bool{}
	var failed []string
	gateDurations := map[string]int64{}
	for _, g := range res.Gates {
		totalMs += g.DurationMs
		if g.DurationMs >= 0 && !g.Cancelled {
			gateDurations[g.Gate] += g.DurationMs
		}
		if g.ExitCode != 0 && !g.Quarantined && !g.Cancelled && !failedSeen[g.Gate] {
			failedSeen[g.Gate] = true
			failed = append(failed, g.Gate)
		}
	}
	if len(gateDurations) == 0 {
		gateDurations = nil
	}
	sort.Strings(failed)
	return AppendHistory(dir, HistoryEntry{
		Command:          "verify",
		Passed:           res.Passed,
		Preset:           res.Preset,
		FailedGates:      failed,
		FlakyGates:       append([]string(nil), res.FlakyGates...),
		QuarantinedGates: append([]string(nil), res.QuarantinedGates...),
		DurationMs:       totalMs,
		GateDurationsMs:  gateDurations,
	})
}

// RecordAuditHistory appends an audit run summary to <dir>/.qakit/history.jsonl.
func RecordAuditHistory(dir string, res AuditResult) error {
	return AppendHistory(dir, HistoryEntry{
		Command:       "audit",
		Passed:        res.Passed,
		AuditFindings: len(res.Findings),
		Waived:        res.Waived,
		Expired:       res.Expired,
	})
}

// RecordCheckHistory appends a check run summary to <dir>/.qakit/history.jsonl.
func RecordCheckHistory(dir string, res CheckResult) error {
	entry := HistoryEntry{
		Command: "check",
		Passed:  res.Passed,
	}
	if res.Status != nil {
		entry.Preset = res.Status.Preset
	}
	if res.Audit != nil {
		entry.AuditFindings = len(res.Audit.Findings)
		entry.Waived = res.Audit.Waived
		entry.Expired = res.Audit.Expired
	}
	if res.Verify != nil {
		if entry.Preset == "" {
			entry.Preset = res.Verify.Preset
		}
		failedSeen := map[string]bool{}
		gateDurations := map[string]int64{}
		for _, g := range res.Verify.Gates {
			entry.DurationMs += g.DurationMs
			if g.DurationMs >= 0 && !g.Cancelled {
				gateDurations[g.Gate] += g.DurationMs
			}
			if g.ExitCode != 0 && !g.Quarantined && !g.Cancelled && !failedSeen[g.Gate] {
				failedSeen[g.Gate] = true
				entry.FailedGates = append(entry.FailedGates, g.Gate)
			}
		}
		if len(gateDurations) > 0 {
			entry.GateDurationsMs = gateDurations
		}
		sort.Strings(entry.FailedGates)
		entry.FlakyGates = append([]string(nil), res.Verify.FlakyGates...)
		entry.QuarantinedGates = append([]string(nil), res.Verify.QuarantinedGates...)
	}
	return AppendHistory(dir, entry)
}

// ReportOptions configures `qakit report`.
type ReportOptions struct {
	Dir        string
	Last       int      // <= 0 uses DefaultReportWindow
	JUnitPaths []string // optional JUnit XML files or directories for per-test flakiness & latency analysis
	Pyramid    bool     // include static test-pyramid layer distribution (unit / api / e2e / perf)
	// AllureDir, when set, writes Allure 2 result files (one per unique test
	// case) into this directory from the JUnitPaths input, ready for
	// `allure serve`/`allure generate`. Requires JUnitPaths.
	AllureDir string
	// Compare, when > 0, compares the latest N history runs ("after") with the
	// N runs before them ("before"): pass-rate delta, new flaky gates, and new
	// failures. Useful for release review ("this week vs last week").
	Compare int
}

// CompareWindow aggregates one window of history runs.
type CompareWindow struct {
	Runs          int         `json:"runs"`
	Passed        int         `json:"passed"`
	PassRate      float64     `json:"passRate"`
	FailedGates   []GateCount `json:"failedGates,omitempty"`
	FlakyGates    []GateCount `json:"flakyGates,omitempty"`
	WaiversLatest int         `json:"waiversLatest,omitempty"`
}

// CompareResult is the before/after comparison of two history windows.
type CompareResult struct {
	Window        int           `json:"window"`
	Before        CompareWindow `json:"before"`
	After         CompareWindow `json:"after"`
	PassRateDelta float64       `json:"passRateDelta"`
	// NewFlaky/NewFailures list gates flaky/failed in After but not in Before.
	NewFlaky    []string `json:"newFlaky,omitempty"`
	NewFailures []string `json:"newFailures,omitempty"`
	// Regressed is true when the pass rate dropped or new failures appeared.
	Regressed bool `json:"regressed"`
}

// summarizeCompareWindow aggregates one slice of history entries.
func summarizeCompareWindow(entries []HistoryEntry) CompareWindow {
	w := CompareWindow{Runs: len(entries)}
	failed := map[string]int{}
	flaky := map[string]int{}
	for _, e := range entries {
		if e.Passed {
			w.Passed++
		}
		for _, g := range e.FailedGates {
			failed[g]++
		}
		for _, g := range e.FlakyGates {
			flaky[g]++
		}
		if e.Command == "audit" || e.Command == "check" {
			w.WaiversLatest = e.Waived
		}
	}
	if w.Runs > 0 {
		w.PassRate = round1(float64(w.Passed) / float64(w.Runs) * 100)
	}
	w.FailedGates = sortedGateCounts(failed)
	w.FlakyGates = sortedGateCounts(flaky)
	return w
}

func sortedGateCounts(m map[string]int) []GateCount {
	if len(m) == 0 {
		return nil
	}
	out := make([]GateCount, 0, len(m))
	for g, c := range m {
		out = append(out, GateCount{Gate: g, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Gate < out[j].Gate
	})
	return out
}

// gateSet builds the set of gate names from a window's flaky/failed counts.
func gateSet(w CompareWindow) map[string]bool {
	set := map[string]bool{}
	for _, g := range w.FlakyGates {
		set["flaky:"+g.Gate] = true
	}
	for _, g := range w.FailedGates {
		set["failed:"+g.Gate] = true
	}
	return set
}

// compareWindows builds the CompareResult for the latest n runs vs the n before.
func compareWindows(entries []HistoryEntry, n int) (*CompareResult, error) {
	if n <= 0 {
		return nil, fmt.Errorf("compare window must be positive, got %d", n)
	}
	if len(entries) < 2 {
		return nil, fmt.Errorf("--compare needs at least 2 recorded runs, have %d", len(entries))
	}
	after := entries[len(entries)-min(n, len(entries)):]
	rest := entries[:len(entries)-len(after)]
	before := rest
	if len(rest) > n {
		before = rest[len(rest)-n:]
	}
	if len(before) == 0 {
		return nil, fmt.Errorf("--compare %d needs more than %d recorded run(s) to form a before-window", n, len(after))
	}
	bw := summarizeCompareWindow(before)
	aw := summarizeCompareWindow(after)
	cr := &CompareResult{
		Window:        n,
		Before:        bw,
		After:         aw,
		PassRateDelta: round1(aw.PassRate - bw.PassRate),
	}
	bset := gateSet(bw)
	aset := gateSet(aw)
	for k := range aset {
		if !bset[k] {
			if strings.HasPrefix(k, "flaky:") {
				cr.NewFlaky = append(cr.NewFlaky, strings.TrimPrefix(k, "flaky:"))
			} else {
				cr.NewFailures = append(cr.NewFailures, strings.TrimPrefix(k, "failed:"))
			}
		}
	}
	sort.Strings(cr.NewFlaky)
	sort.Strings(cr.NewFailures)
	cr.Regressed = cr.PassRateDelta < -0.0001 || len(cr.NewFailures) > 0
	return cr, nil
}

// AllureExport summarizes a written Allure results directory.
type AllureExport struct {
	Dir     string `json:"dir"`
	Results int    `json:"results"`
}

// GateDurationTrend tracks latency drift for one gate across recorded runs.
type GateDurationTrend struct {
	Gate       string  `json:"gate"`
	Samples    int     `json:"samples"`
	P50Ms      int64   `json:"p50Ms"`
	P95Ms      int64   `json:"p95Ms"`
	LatestMs   int64   `json:"latestMs"`
	DriftPct   float64 `json:"driftPct"`
	Regression bool    `json:"regression"`
}

// GateCount counts how many runs in the report window hit a given gate status.
type GateCount struct {
	Gate  string `json:"gate"`
	Count int    `json:"count"`
}

// WaiverTrend summarizes active waiver counts across audit/check runs in the window.
type WaiverTrend struct {
	Samples int `json:"samples"`
	First   int `json:"first"`
	Latest  int `json:"latest"`
	Delta   int `json:"delta"`
}

// ReportResult aggregates local run trends from <dir>/.qakit/history.jsonl.
type ReportResult struct {
	Dir            string              `json:"dir"`
	HistoryPath    string              `json:"historyPath"`
	Exists         bool                `json:"exists"`
	TotalRuns      int                 `json:"totalRuns"`
	WindowRuns     int                 `json:"windowRuns"`
	PassedRuns     int                 `json:"passedRuns"`
	FailedRuns     int                 `json:"failedRuns"`
	PassRate       float64             `json:"passRate"`
	TopFlakyGates  []GateCount         `json:"topFlakyGates,omitempty"`
	TopFailedGates []GateCount         `json:"topFailedGates,omitempty"`
	TopQuarantined []GateCount         `json:"topQuarantined,omitempty"`
	GateDurations  []GateDurationTrend `json:"gateDurations,omitempty"`
	Waivers        WaiverTrend         `json:"waivers"`
	JUnit          *JUnitAnalysis      `json:"junit,omitempty"`
	Pyramid        *PyramidSummary     `json:"pyramid,omitempty"`
	Allure         *AllureExport       `json:"allure,omitempty"`
	Compare        *CompareResult      `json:"compare,omitempty"`
	Recent         []HistoryEntry      `json:"recent,omitempty"`
}

// Report reads <dir>/.qakit/history.jsonl and summarizes pass rate, flaky/failed
// gates, quarantined gates, and waiver trend over the last opts.Last runs.
func Report(opts ReportOptions) (ReportResult, error) {
	dir := opts.Dir
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	window := opts.Last
	if window <= 0 {
		window = DefaultReportWindow
	}
	path := HistoryFilePath(dir)
	res := ReportResult{
		Dir:         dir,
		HistoryPath: path,
	}

	if len(opts.JUnitPaths) > 0 {
		ja, jerr := AnalyzeJUnit(opts.JUnitPaths)
		if jerr != nil {
			return ReportResult{}, jerr
		}
		res.JUnit = &ja
	}
	if opts.Pyramid {
		py, perr := AnalyzePyramid(dir)
		if perr != nil {
			return ReportResult{}, perr
		}
		res.Pyramid = &py
	}
	if opts.AllureDir != "" {
		if len(opts.JUnitPaths) == 0 {
			return ReportResult{}, fmt.Errorf("--allure requires --junit input (the Allure results are built from JUnit XML)")
		}
		n, aerr := WriteAllureResults(opts.JUnitPaths, opts.AllureDir)
		if aerr != nil {
			return ReportResult{}, aerr
		}
		res.Allure = &AllureExport{Dir: opts.AllureDir, Results: n}
	}

	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return res, nil
		}
		return ReportResult{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	res.Exists = true
	var entries []HistoryEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var e HistoryEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return ReportResult{}, fmt.Errorf("parse %s line %d: %w", path, lineNo, err)
		}
		entries = append(entries, e)
	}
	if err := scanner.Err(); err != nil {
		return ReportResult{}, fmt.Errorf("read %s: %w", path, err)
	}

	res.TotalRuns = len(entries)
	if len(entries) == 0 {
		return res, nil
	}

	if opts.Compare > 0 {
		cr, cerr := compareWindows(entries, opts.Compare)
		if cerr != nil {
			return ReportResult{}, cerr
		}
		res.Compare = cr
	}

	slice := entries
	if len(slice) > window {
		slice = slice[len(slice)-window:]
	}
	res.WindowRuns = len(slice)
	res.Recent = slice

	flakyCounts := map[string]int{}
	failedCounts := map[string]int{}
	quarCounts := map[string]int{}
	gateDurs := map[string][]int64{}
	var waiverSamples []int

	for _, e := range slice {
		if e.Passed {
			res.PassedRuns++
		} else {
			res.FailedRuns++
		}
		for _, g := range e.FlakyGates {
			flakyCounts[g]++
		}
		for _, g := range e.FailedGates {
			failedCounts[g]++
		}
		for _, g := range e.QuarantinedGates {
			quarCounts[g]++
		}
		for g, ms := range e.GateDurationsMs {
			if ms >= 0 {
				gateDurs[g] = append(gateDurs[g], ms)
			}
		}
		if e.Command == "audit" || e.Command == "check" {
			waiverSamples = append(waiverSamples, e.Waived)
		}
	}

	res.PassRate = math.Round((float64(res.PassedRuns)/float64(res.WindowRuns))*1000) / 10
	res.TopFlakyGates = sortGateCounts(flakyCounts)
	res.TopFailedGates = sortGateCounts(failedCounts)
	res.TopQuarantined = sortGateCounts(quarCounts)
	res.GateDurations = computeGateDurationTrends(gateDurs)
	if len(waiverSamples) > 0 {
		res.Waivers = WaiverTrend{
			Samples: len(waiverSamples),
			First:   waiverSamples[0],
			Latest:  waiverSamples[len(waiverSamples)-1],
			Delta:   waiverSamples[len(waiverSamples)-1] - waiverSamples[0],
		}
	}
	return res, nil
}

func computeGateDurationTrends(samples map[string][]int64) []GateDurationTrend {
	if len(samples) == 0 {
		return nil
	}
	out := make([]GateDurationTrend, 0, len(samples))
	for gate, vals := range samples {
		if len(vals) == 0 {
			continue
		}
		latest := vals[len(vals)-1]
		sorted := append([]int64(nil), vals...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		p50 := percentileInt64(sorted, 0.50)
		p95 := percentileInt64(sorted, 0.95)
		var driftPct float64
		if p50 > 0 {
			driftPct = math.Round((float64(latest-p50)/float64(p50))*1000) / 10
		}
		out = append(out, GateDurationTrend{
			Gate:       gate,
			Samples:    len(vals),
			P50Ms:      p50,
			P95Ms:      p95,
			LatestMs:   latest,
			DriftPct:   driftPct,
			Regression: len(vals) >= 3 && p50 > 0 && driftPct > 30.0,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Regression != out[j].Regression {
			return out[i].Regression
		}
		if out[i].P95Ms != out[j].P95Ms {
			return out[i].P95Ms > out[j].P95Ms
		}
		return out[i].Gate < out[j].Gate
	})
	return out
}

func percentileInt64(sorted []int64, p float64) int64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil(p*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func sortGateCounts(m map[string]int) []GateCount {
	if len(m) == 0 {
		return nil
	}
	out := make([]GateCount, 0, len(m))
	for g, c := range m {
		out = append(out, GateCount{Gate: g, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Gate < out[j].Gate
	})
	return out
}

// LastFailedGates inspects <dir>/.qakit/history.jsonl and returns the sorted
// unique failed/flaky gate names from the most recent recorded verify or check
// run. Returns an error when no history exists or when the latest run passed
// with no failed/flaky gates.
func LastFailedGates(dir string) ([]string, error) {
	path := HistoryFilePath(dir)
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("no local run history at %s (run `qakit verify --record` first)", path)
		}
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	var entries []HistoryEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var e HistoryEntry
		if json.Unmarshal([]byte(line), &e) == nil {
			entries = append(entries, e)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no local run history at %s (run `qakit verify --record` first)", path)
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Command != "verify" && e.Command != "check" {
			continue
		}
		seen := make(map[string]bool)
		var out []string
		for _, g := range append(append([]string(nil), e.FailedGates...), e.FlakyGates...) {
			if g != "" && !seen[g] {
				seen[g] = true
				out = append(out, g)
			}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("the latest recorded %s run (%s) had no failed or flaky gates", e.Command, e.Timestamp)
		}
		sort.Strings(out)
		return out, nil
	}
	return nil, fmt.Errorf("no recorded verify or check runs found in %s", path)
}
