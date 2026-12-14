package mcp_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/mcp"
)

// toolText extracts the single text content of a tools/call response and
// fails the test when the call itself errored at the RPC level.
func toolText(t *testing.T, resp mcp.Response) (string, bool) {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("tool call returned RPC error: %+v", resp.Error)
	}
	raw, _ := json.Marshal(resp.Result)
	var res struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("unmarshal tool result: %v\nraw: %s", err, raw)
	}
	if len(res.Content) != 1 || res.Content[0].Type != "text" {
		t.Fatalf("expected a single text content, got: %s", raw)
	}
	return res.Content[0].Text, res.IsError
}

func TestMCPReportTool(t *testing.T) {
	dir := t.TempDir()
	if err := engine.AppendHistory(dir, engine.HistoryEntry{
		Timestamp:  "2026-12-14T12:00:00Z",
		Command:    "verify",
		Passed:     true,
		Preset:     "ai-overlay",
		FlakyGates: []string{"tests"},
	}); err != nil {
		t.Fatalf("seed history: %v", err)
	}

	text, isErr := toolText(t, callTool(t, "qakit_report", map[string]any{"dir": dir}))
	if isErr {
		t.Fatalf("a repository with recorded history must not error: %s", text)
	}
	for _, want := range []string{`"exists": true`, `"passRate"`, `"topFlakyGates"`, "tests"} {
		if !strings.Contains(text, want) {
			t.Errorf("report output is missing %q:\n%s", want, text)
		}
	}

	// The last window must be honored and validated: out-of-range values are
	// rejected instead of silently falling back to the default.
	windowed, isErr := toolText(t, callTool(t, "qakit_report", map[string]any{"dir": dir, "last": 1}))
	if isErr {
		t.Fatalf("last=1 must be accepted: %s", windowed)
	}
	if !strings.Contains(windowed, `"windowRuns": 1`) {
		t.Errorf("last=1 must cap the report window:\n%s", windowed)
	}
	for _, bad := range []int{0, 501} {
		msg, isErr := toolText(t, callTool(t, "qakit_report", map[string]any{"dir": dir, "last": bad}))
		if !isErr {
			t.Errorf("last=%d must be rejected, got: %s", bad, msg)
		}
		if !strings.Contains(msg, "between 1 and 500") {
			t.Errorf("the rejection must explain the accepted range, got: %s", msg)
		}
	}

	// A repository that never opted into recording reports exists=false, not
	// an error: the agent must be able to distinguish "no data" from "failed".
	empty, isErr := toolText(t, callTool(t, "qakit_report", map[string]any{"dir": t.TempDir()}))
	if isErr {
		t.Fatalf("a repository without history must not error: %s", empty)
	}
	if !strings.Contains(empty, `"exists": false`) {
		t.Errorf("a repository without history must report exists=false:\n%s", empty)
	}

	// Optional junitPaths surfaces per-test-case flakiness over MCP.
	junitDir := t.TempDir()
	junitFile := filepath.Join(junitDir, "run.xml")
	junitXML := `<testsuite name="e2e"><testcase classname="pay.spec.ts" name="charge" time="0.5"/><testcase classname="pay.spec.ts" name="charge" time="0.7"><failure message="timeout"/></testcase></testsuite>`
	if err := os.WriteFile(junitFile, []byte(junitXML), 0o644); err != nil {
		t.Fatalf("write junit: %v", err)
	}
	withJUnit, isErr := toolText(t, callTool(t, "qakit_report", map[string]any{"dir": junitDir, "junitPaths": []string{junitFile}}))
	if isErr {
		t.Fatalf("qakit_report with junitPaths failed: %s", withJUnit)
	}
	var parsed engine.ReportResult
	if err := json.Unmarshal([]byte(withJUnit), &parsed); err != nil {
		t.Fatalf("unmarshal qakit_report with junitPaths: %v\n%s", err, withJUnit)
	}
	if parsed.JUnit == nil || len(parsed.JUnit.FlakyCases) != 1 || parsed.JUnit.FlakyCases[0].ID != "pay.spec.ts > charge" {
		t.Errorf("expected flaky test case in MCP qakit_report, got: %+v", parsed.JUnit)
	}

	// The pyramid flag must reach the engine exactly like the CLI --pyramid flag.
	pyDir := t.TempDir()
	spec := filepath.Join(pyDir, "e2e", "app.spec.ts")
	if err := os.MkdirAll(filepath.Dir(spec), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(spec, []byte("test('a', () => {});\n"), 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	withPyramid, isErr := toolText(t, callTool(t, "qakit_report", map[string]any{"dir": pyDir, "pyramid": true}))
	if isErr {
		t.Fatalf("qakit_report with pyramid failed: %s", withPyramid)
	}
	var parsedPy engine.ReportResult
	if err := json.Unmarshal([]byte(withPyramid), &parsedPy); err != nil {
		t.Fatalf("unmarshal qakit_report with pyramid: %v\n%s", err, withPyramid)
	}
	if parsedPy.Pyramid == nil || parsedPy.Pyramid.TotalFiles != 1 || parsedPy.Pyramid.Layers[2].Layer != "e2e" || parsedPy.Pyramid.Layers[2].Cases != 1 {
		t.Errorf("expected one e2e case in MCP qakit_report pyramid, got: %+v", parsedPy.Pyramid)
	}
	withoutPyramid, isErr := toolText(t, callTool(t, "qakit_report", map[string]any{"dir": pyDir}))
	if isErr {
		t.Fatalf("qakit_report without pyramid failed: %s", withoutPyramid)
	}
	if strings.Contains(withoutPyramid, `"pyramid"`) {
		t.Errorf("pyramid must be omitted unless requested:\n%s", withoutPyramid)
	}
}

func TestMCPTraceTool(t *testing.T) {
	dir := t.TempDir()
	planPath := filepath.Join(dir, "docs", "test-plans", "orders.md")
	if err := os.MkdirAll(filepath.Dir(planPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(planPath, []byte("- CP-001 place order\n- CP-002 cancel order\n"), 0o644); err != nil {
		t.Fatalf("write plan: %v", err)
	}
	testPath := filepath.Join(dir, "tests", "orders.spec.ts")
	if err := os.MkdirAll(filepath.Dir(testPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(testPath, []byte(`test("CP-001 place order", () => {});`), 0o644); err != nil {
		t.Fatalf("write test: %v", err)
	}

	text, isErr := toolText(t, callTool(t, "qakit_trace", map[string]any{"dir": dir}))
	if isErr {
		t.Fatalf("qakit_trace failed: %s", text)
	}
	for _, want := range []string{`"passed": false`, `"CP-001"`, `"CP-002"`} {
		if !strings.Contains(text, want) {
			t.Errorf("qakit_trace missing %q:\n%s", want, text)
		}
	}
}
