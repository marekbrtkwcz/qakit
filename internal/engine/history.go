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
	Timestamp        string   `json:"timestamp"`
	Command          string   `json:"command"` // verify | audit | check
	Passed           bool     `json:"passed"`
	Preset           string   `json:"preset,omitempty"`
	FailedGates      []string `json:"failedGates,omitempty"`
	FlakyGates       []string `json:"flakyGates,omitempty"`
	QuarantinedGates []string `json:"quarantinedGates,omitempty"`
	AuditFindings    int      `json:"auditFindings,omitempty"`
	Waived           int      `json:"waived,omitempty"`
	Expired          int      `json:"expired,omitempty"`
	DurationMs       int64    `json:"durationMs,omitempty"`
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
	for _, g := range res.Gates {
		totalMs += g.DurationMs
		if g.ExitCode != 0 && !g.Quarantined && !g.Cancelled && !failedSeen[g.Gate] {
			failedSeen[g.Gate] = true
			failed = append(failed, g.Gate)
		}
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
		for _, g := range res.Verify.Gates {
			entry.DurationMs += g.DurationMs
			if g.ExitCode != 0 && !g.Quarantined && !g.Cancelled && !failedSeen[g.Gate] {
				failedSeen[g.Gate] = true
				entry.FailedGates = append(entry.FailedGates, g.Gate)
			}
		}
		sort.Strings(entry.FailedGates)
		entry.FlakyGates = append([]string(nil), res.Verify.FlakyGates...)
		entry.QuarantinedGates = append([]string(nil), res.Verify.QuarantinedGates...)
	}
	return AppendHistory(dir, entry)
}

// ReportOptions configures `qakit report`.
type ReportOptions struct {
	Dir  string
	Last int // <= 0 uses DefaultReportWindow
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
	Dir            string         `json:"dir"`
	HistoryPath    string         `json:"historyPath"`
	Exists         bool           `json:"exists"`
	TotalRuns      int            `json:"totalRuns"`
	WindowRuns     int            `json:"windowRuns"`
	PassedRuns     int            `json:"passedRuns"`
	FailedRuns     int            `json:"failedRuns"`
	PassRate       float64        `json:"passRate"`
	TopFlakyGates  []GateCount    `json:"topFlakyGates,omitempty"`
	TopFailedGates []GateCount    `json:"topFailedGates,omitempty"`
	TopQuarantined []GateCount    `json:"topQuarantined,omitempty"`
	Waivers        WaiverTrend    `json:"waivers"`
	Recent         []HistoryEntry `json:"recent,omitempty"`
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

	slice := entries
	if len(slice) > window {
		slice = slice[len(slice)-window:]
	}
	res.WindowRuns = len(slice)
	res.Recent = slice

	flakyCounts := map[string]int{}
	failedCounts := map[string]int{}
	quarCounts := map[string]int{}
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
		if e.Command == "audit" || e.Command == "check" {
			waiverSamples = append(waiverSamples, e.Waived)
		}
	}

	res.PassRate = math.Round((float64(res.PassedRuns)/float64(res.WindowRuns))*1000) / 10
	res.TopFlakyGates = sortGateCounts(flakyCounts)
	res.TopFailedGates = sortGateCounts(failedCounts)
	res.TopQuarantined = sortGateCounts(quarCounts)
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
