package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/toolradar"
)

func TestMCPRadarTool(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/npm/@biomejs/biome/latest" || r.URL.Path == "/npm/%40biomejs%2Fbiome/latest":
			_, _ = w.Write([]byte(`{"version":"2.6.11"}`))
		case r.URL.Path == "/osv/v1/querybatch" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"results":[{"vulns":[{"id":"GHSA-mcp-9999","summary":"Test advisory"}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	orig := newMCPRadarClient
	newMCPRadarClient = func(timeout time.Duration, token string, fetchNotes bool) *toolradar.Client {
		c := toolradar.NewClient(timeout, token, fetchNotes)
		c.NPMBaseURL = srv.URL + "/npm"
		c.OSVBaseURL = srv.URL + "/osv"
		return c
	}
	t.Cleanup(func() { newMCPRadarClient = orig })

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"devDependencies":{"@biomejs/biome":"^2.6.10"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "biome.json"), []byte(`{"$schema":"https://biomejs.dev/schemas/2.6.9/schema.json"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	callReq, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "qakit_radar",
			"arguments": map[string]any{"dir": dir, "security": true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`
	notif := `{"jsonrpc":"2.0","method":"notifications/initialized"}`

	var out bytes.Buffer
	s := NewServer("1.8.1-test")
	if err := s.Serve(strings.NewReader(initReq+"\n"+notif+"\n"+string(callReq)+"\n"), &out); err != nil {
		t.Fatalf("Serve failed: %v", err)
	}

	var callResp *Response
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var r Response
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("unmarshal response %q: %v", line, err)
		}
		if string(r.ID) == "2" {
			callResp = &r
			break
		}
	}
	if callResp == nil || callResp.Error != nil {
		t.Fatalf("qakit_radar RPC error: %+v\nraw:\n%s", callResp, out.String())
	}
	raw, _ := json.Marshal(callResp.Result)
	var callRes CallToolResult
	if err := json.Unmarshal(raw, &callRes); err != nil {
		t.Fatalf("unmarshal CallToolResult: %v\n%s", err, raw)
	}
	if callRes.IsError || len(callRes.Content) != 1 {
		t.Fatalf("unexpected qakit_radar result: %+v", callRes)
	}
	var rep toolradar.Report
	if err := json.Unmarshal([]byte(callRes.Content[0].Text), &rep); err != nil {
		t.Fatalf("unmarshal qakit_radar output: %v\n%s", err, callRes.Content[0].Text)
	}
	if rep.Summary.Total != 1 || rep.Summary.Patch != 1 || rep.Summary.Vulnerable != 1 || rep.Summary.SchemaDrifts != 1 {
		t.Fatalf("unexpected qakit_radar summary: %+v", rep.Summary)
	}
}
