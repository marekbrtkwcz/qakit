package cli

import (
	"bytes"
	"encoding/json"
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
