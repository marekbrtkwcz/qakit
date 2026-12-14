package mcp_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// Quarantine stays CLI-only on purpose: an entry decides which quality gates can
// block a build, so an agent must not be able to create one through MCP (the
// hooks module blocks the file edit, and `qakit quarantine` needs a terminal or
// an explicit --yes). This test pins that contract.
func TestQuarantineIsNotExposedAsAnMCPTool(t *testing.T) {
	responses := sendRequests(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	raw, _ := json.Marshal(responses[0].Result)
	var res struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}
	if len(res.Tools) == 0 {
		t.Fatal("tools/list returned no tools")
	}
	for _, tool := range res.Tools {
		if strings.Contains(tool.Name, "quarantine") {
			t.Fatalf("quarantine must stay CLI-only so an agent cannot silence a gate, found MCP tool %q", tool.Name)
		}
	}
}
