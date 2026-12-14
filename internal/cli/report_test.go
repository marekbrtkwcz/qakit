package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func TestReportCLIEmptyAndPopulated(t *testing.T) {
	dir := t.TempDir()

	// Empty repo -> exit 0 with helpful hint.
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"report", "--dir", dir, "--plain"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report empty: %v", err)
	}
	if !strings.Contains(out.String(), "No local history recorded yet") {
		t.Fatalf("unexpected empty output:\n%s", out.String())
	}

	// Record one audit run and query --json.
	if err := engine.RecordAuditHistory(dir, engine.AuditResult{Passed: true, Waived: 3}); err != nil {
		t.Fatalf("RecordAuditHistory: %v", err)
	}
	cmd2 := NewRootCmd()
	out.Reset()
	cmd2.SetOut(&out)
	cmd2.SetErr(&bytes.Buffer{})
	cmd2.SetArgs([]string{"report", "--dir", dir, "--json"})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("report json: %v", err)
	}
	var res engine.ReportResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal report json: %v", err)
	}
	if !res.Exists || res.TotalRuns != 1 || res.Waivers.Latest != 3 {
		t.Fatalf("unexpected report payload: %+v", res)
	}
}

// `report --summary` and `--github-summary` give the CI step summary the
// flaky/quarantine trends — the same surface `qakit check` already has.
func TestReportCLISummaryAndGitHubSummary(t *testing.T) {
	dir := t.TempDir()
	if err := engine.AppendHistory(dir, engine.HistoryEntry{
		Timestamp:   "2026-12-15T09:00:00Z",
		Command:     "verify",
		Passed:      false,
		FailedGates: []string{"tests"},
		FlakyGates:  []string{"lint"},
	}); err != nil {
		t.Fatalf("seed history: %v", err)
	}

	summaryPath := filepath.Join(t.TempDir(), "trend.md")
	ghPath := filepath.Join(t.TempDir(), "step-summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", ghPath)

	var out bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"report", "--dir", dir, "--summary", summaryPath, "--github-summary", "--plain"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report --summary --github-summary: %v", err)
	}

	summary, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatalf("the Markdown summary must be written: %v", err)
	}
	for _, want := range []string{
		"## qakit report — " + dir,
		"| 1 | 1 | 0 | 1 | 0.0% |",
		"**Flaky gates:** `lint` (1x)",
		"**Failed gates:** `tests` (1x)",
		"### Recent runs",
		"**FAIL**",
	} {
		if !strings.Contains(string(summary), want) {
			t.Errorf("the Markdown summary is missing %q:\n%s", want, summary)
		}
	}

	gh, err := os.ReadFile(ghPath)
	if err != nil {
		t.Fatalf("the GitHub step summary must be appended: %v", err)
	}
	if !strings.Contains(string(gh), "qakit report") {
		t.Errorf("the GitHub step summary must carry the report:\n%s", gh)
	}

	// A repository without history renders an explicit section, not an
	// error, so a CI job can attach the summary unconditionally.
	emptySummary := filepath.Join(t.TempDir(), "empty.md")
	var out2 bytes.Buffer
	cmd = NewRootCmd()
	cmd.SetOut(&out2)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"report", "--dir", t.TempDir(), "--summary", emptySummary})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report --summary without history must pass: %v", err)
	}
	empty, err := os.ReadFile(emptySummary)
	if err != nil || !strings.Contains(string(empty), "no local history") {
		t.Errorf("a repository without history must render the explicit section (err: %v):\n%s", err, empty)
	}
}
