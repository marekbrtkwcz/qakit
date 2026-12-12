package mcp_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func doctorFixResult(t *testing.T, dir string) (text string, isError bool) {
	t.Helper()
	resp := callTool(t, "qakit_doctor_fix", map[string]any{"dir": dir})
	if resp.Error != nil {
		t.Fatalf("qakit_doctor_fix RPC error: %+v", resp.Error)
	}
	raw, _ := json.Marshal(resp.Result)
	var res struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &res); err != nil || len(res.Content) != 1 {
		t.Fatalf("unexpected tool result: %s (%v)", raw, err)
	}
	return res.Content[0].Text, res.IsError
}

func TestMCPDoctorFixIsAnnotatedAsMutating(t *testing.T) {
	responses := sendRequests(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	raw, _ := json.Marshal(responses[0].Result)
	var res struct {
		Tools []struct {
			Name        string `json:"name"`
			Annotations struct {
				ReadOnlyHint *bool `json:"readOnlyHint"`
			} `json:"annotations"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}
	for _, tool := range res.Tools {
		if tool.Name == "qakit_doctor_fix" {
			if tool.Annotations.ReadOnlyHint == nil || *tool.Annotations.ReadOnlyHint {
				t.Fatalf("qakit_doctor_fix must not be read-only: %s", raw)
			}
			return
		}
	}
	t.Fatalf("qakit_doctor_fix missing from tools/list")
}

func TestMCPDoctorFixRequiresManifest(t *testing.T) {
	text, isError := doctorFixResult(t, t.TempDir())
	if !isError || !strings.Contains(text, ".qakit.json") {
		t.Fatalf("expected an error naming .qakit.json, got isError=%v: %s", isError, text)
	}
}

func TestMCPDoctorFixRejectsBrokenManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".qakit.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if text, isError := doctorFixResult(t, dir); !isError {
		t.Fatalf("expected an error for a broken manifest, got: %s", text)
	}
}

func TestMCPDoctorFixAddsAgentsReference(t *testing.T) {
	dir := t.TempDir()
	if resp := callTool(t, "qakit_init", map[string]any{"dir": dir, "preset": "ai-overlay", "adapters": []string{"agy"}}); resp.Error != nil {
		t.Fatalf("qakit_init: %+v", resp.Error)
	}
	claude := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(claude, []byte("# Project\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, isError := doctorFixResult(t, dir)
	if isError || !strings.Contains(text, `"claude-md"`) {
		t.Fatalf("expected a claude-md fix, got isError=%v: %s", isError, text)
	}
	data, err := os.ReadFile(claude)
	if err != nil || !strings.Contains(string(data), "@AGENTS.md") {
		t.Fatalf("CLAUDE.md not fixed: %q (%v)", data, err)
	}
}
