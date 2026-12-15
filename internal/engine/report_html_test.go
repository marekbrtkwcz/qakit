package engine

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteReportHTMLSelfContained(t *testing.T) {
	t.Parallel()

	res := ReportResult{
		Dir:         "/repo/app",
		HistoryPath: "/repo/app/.qakit/history.jsonl",
		Exists:      true,
		TotalRuns:   5,
		WindowRuns:  5,
		PassedRuns:  4,
		FailedRuns:  1,
		PassRate:    80.0,
		TopFlakyGates: []GateCount{
			{Gate: "e2e", Count: 2},
		},
		Waivers: WaiverTrend{First: 3, Latest: 1, Delta: -2, Samples: 4},
		GateDurations: []GateDurationTrend{
			{Gate: "tests", Samples: 5, P50Ms: 1200, P95Ms: 2500, LatestMs: 3100, DriftPct: 158.3, Regression: true},
		},
		Recent: []HistoryEntry{
			{Timestamp: "2026-12-15T09:00:00Z", Command: "verify", Passed: true},
			{Timestamp: "2026-12-15T10:00:00Z", Command: "check", Passed: false, FailedGates: []string{"e2e"}},
		},
	}

	var buf bytes.Buffer
	if err := WriteReportHTML(&buf, res); err != nil {
		t.Fatalf("WriteReportHTML failed: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		"<!DOCTYPE html>",
		"80.0%",
		"e2e (2x)",
		"REGRESSION",
		"2026-12-15T10:00:00Z",
		"Zero external assets",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML missing %q", want)
		}
	}
	// Verify no external CDN links.
	if strings.Contains(html, "http://") || strings.Contains(html, "https://") {
		t.Errorf("HTML report must be strictly self-contained with no external URLs")
	}
}

func TestWriteReportHTMLEmptyHistory(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := WriteReportHTML(&buf, ReportResult{Dir: ".", HistoryPath: ".qakit/history.jsonl"}); err != nil {
		t.Fatalf("WriteReportHTML empty failed: %v", err)
	}
	if !strings.Contains(buf.String(), "No local run history yet.") {
		t.Errorf("expected empty-history guidance in HTML")
	}
}
