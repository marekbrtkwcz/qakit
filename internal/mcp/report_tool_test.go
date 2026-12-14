package mcp_test

import (
	"encoding/json"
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
}
