package mcp_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/mcp"
)

func sendRequests(t *testing.T, lines ...string) []mcp.Response {
	t.Helper()
	input := strings.NewReader(strings.Join(lines, "\n") + "\n")
	var out bytes.Buffer

	srv := mcp.NewServer("0.3.0-test")
	if err := srv.Serve(input, &out); err != nil {
		t.Fatalf("Serve failed: %v", err)
	}

	var responses []mcp.Response
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var resp mcp.Response
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			t.Fatalf("unmarshal response %q: %v", line, err)
		}
		responses = append(responses, resp)
	}
	return responses
}

func TestMCPHandshakeListsAndPrompts(t *testing.T) {
	dir := t.TempDir()
	customOverlay := "# Custom Local QA Rules\n- Always run smoke tests.\n"
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(customOverlay), 0o644); err != nil {
		t.Fatalf("seed AGENTS.md: %v", err)
	}

	promptGetReq, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      6,
		"method":  "prompts/get",
		"params": map[string]any{
			"name": "qa-planner",
			"arguments": map[string]string{
				"task": "Plan API contract tests for /orders",
				"dir":  dir,
			},
		},
	})

	responses := sendRequests(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"qakit://skills/qa-quality-gates"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"prompts/list"}`,
		string(promptGetReq),
	)

	// Notification has no response, so 6 requests -> 6 responses.
	if len(responses) != 6 {
		t.Fatalf("expected 6 responses, got %d", len(responses))
	}

	// 1. initialize
	if responses[0].Error != nil {
		t.Fatalf("initialize error: %+v", responses[0].Error)
	}
	initBytes, _ := json.Marshal(responses[0].Result)
	if !strings.Contains(string(initBytes), `"name":"qakit"`) || !strings.Contains(string(initBytes), `"0.3.0-test"`) || !strings.Contains(string(initBytes), `"protocolVersion":"2025-03-26"`) {
		t.Fatalf("unexpected initialize result: %s", string(initBytes))
	}

	// 2. tools/list (includes MCP 2025-03-26 annotations)
	toolsBytes, _ := json.Marshal(responses[1].Result)
	for _, want := range []string{"qakit_doctor", "qakit_status", "qakit_init", "qakit_sync", "qakit_add", "qakit_remove", "qakit_diff", "qakit_list", `"readOnlyHint":true`, `"destructiveHint":true`} {
		if !strings.Contains(string(toolsBytes), want) {
			t.Errorf("expected %q in tools/list: %s", want, string(toolsBytes))
		}
	}

	// 3. resources/list
	resBytes, _ := json.Marshal(responses[2].Result)
	for _, want := range []string{"qakit://skills/qa-quality-gates", "qakit://agents/qa-planner", "qakit://presets/web-e2e/AGENTS.md", "qakit://modules/mcp-config"} {
		if !strings.Contains(string(resBytes), want) {
			t.Errorf("expected resource %q in resources/list", want)
		}
	}

	// 4. resources/read
	readBytes, _ := json.Marshal(responses[3].Result)
	if !strings.Contains(string(readBytes), "Green Twice in a Row") {
		t.Fatalf("expected qa-quality-gates content in resources/read, got: %s", string(readBytes))
	}

	// 5. prompts/list (includes core roles and module roles like qa-ux-auditor)
	promptsBytes, _ := json.Marshal(responses[4].Result)
	for _, role := range []string{"qa-planner", "qa-writer", "qa-refactor", "qa-review", "qa-ux-auditor"} {
		if !strings.Contains(string(promptsBytes), role) {
			t.Errorf("expected prompt %q in prompts/list", role)
		}
	}

	// 6. prompts/get includes role body, local AGENTS.md, and task.
	getBytes, _ := json.Marshal(responses[5].Result)
	if !strings.Contains(string(getBytes), "Custom Local QA Rules") || !strings.Contains(string(getBytes), "Plan API contract tests for /orders") {
		t.Fatalf("expected AGENTS.md and task in prompts/get, got: %s", string(getBytes))
	}

	// 7. prompts/get also resolves module-contributed roles like qa-ux-auditor.
	modPromptRes := sendRequests(t, `{"jsonrpc":"2.0","id":7,"method":"prompts/get","params":{"name":"qa-ux-auditor","arguments":{"task":"Audit checkout modal"}}}`)
	if len(modPromptRes) != 1 || modPromptRes[0].Error != nil {
		t.Fatalf("expected qa-ux-auditor prompt to succeed, got: %+v", modPromptRes)
	}
	modPromptBytes, _ := json.Marshal(modPromptRes[0].Result)
	if !strings.Contains(string(modPromptBytes), "Audit checkout modal") {
		t.Fatalf("expected task in qa-ux-auditor prompt, got: %s", string(modPromptBytes))
	}
}

func TestMCPToolsCallLifecycle(t *testing.T) {
	dir := t.TempDir()

	mkCall := func(id int, name string, args map[string]any) string {
		b, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      name,
				"arguments": args,
			},
		})
		return string(b)
	}

	responses := sendRequests(t,
		mkCall(1, "qakit_init", map[string]any{"dir": dir, "preset": "ai-overlay", "adapters": []string{"agy"}, "dry_run": true}),
		mkCall(2, "qakit_init", map[string]any{"dir": dir, "preset": "ai-overlay", "adapters": []string{"agy"}, "dry_run": false}),
		mkCall(3, "qakit_add", map[string]any{"dir": dir, "modules": []string{"mcp-config"}}),
		mkCall(4, "qakit_status", map[string]any{"dir": dir}),
		mkCall(5, "qakit_sync", map[string]any{"dir": dir, "dry_run": true}),
		mkCall(6, "qakit_doctor", map[string]any{"tools": []string{"git"}}),
	)

	if len(responses) != 6 {
		t.Fatalf("expected 6 tool responses, got %d", len(responses))
	}
	for i, r := range responses {
		if r.Error != nil {
			t.Fatalf("call %d returned RPC error: %+v", i+1, r.Error)
		}
	}

	// Verify .mcp.json was created by qakit_add mcp-config.
	mcpCfg, err := os.ReadFile(filepath.Join(dir, ".mcp.json"))
	if err != nil {
		t.Fatalf("expected .mcp.json created via qakit_add: %v", err)
	}
	if !strings.Contains(string(mcpCfg), `"command": "qakit"`) {
		t.Fatalf("unexpected .mcp.json content:\n%s", string(mcpCfg))
	}

	// Verify qakit_status reports 0 drift.
	statusBytes, _ := json.Marshal(responses[3].Result)
	if !strings.Contains(string(statusBytes), `\"modified\": 0`) || !strings.Contains(string(statusBytes), `\"missing\": 0`) {
		t.Fatalf("expected clean status from qakit_status tool, got: %s", string(statusBytes))
	}
}

// The read-only catalog/diff/verify tools must be callable by an agent:
// qakit_list returns the catalog, qakit_diff reports drift as unified diffs,
// and qakit_verify reports the no-gates case honestly (passed=false + note).
func TestMCPListDiffVerifyTools(t *testing.T) {
	dir := t.TempDir()

	mkCall := func(id int, name string, args map[string]any) string {
		b, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"method":  "tools/call",
			"params":  map[string]any{"name": name, "arguments": args},
		})
		return string(b)
	}
	toolText := func(t *testing.T, resp mcp.Response) string {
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
		return res.Content[0].Text
	}

	responses := sendRequests(t,
		mkCall(1, "qakit_init", map[string]any{"dir": dir, "preset": "ai-overlay", "adapters": []string{"agy"}}),
		mkCall(2, "qakit_list", nil),
		mkCall(3, "qakit_diff", map[string]any{"dir": dir}),
		mkCall(4, "qakit_verify", map[string]any{"dir": dir}),
	)
	if len(responses) != 4 {
		t.Fatalf("expected 4 responses, got %d", len(responses))
	}

	// qakit_list: catalog with presets, modules, adapters.
	listText := toolText(t, responses[1])
	for _, want := range []string{`"presets"`, `"ai-overlay"`, `"web-e2e"`, `"modules"`, `"ci-pipeline"`, `"adapters"`, `"agy"`} {
		if !strings.Contains(listText, want) {
			t.Errorf("expected %q in qakit_list payload:\n%s", want, listText)
		}
	}

	// qakit_diff on a clean repo: no entries.
	cleanDiff := toolText(t, responses[2])
	if !strings.Contains(cleanDiff, `"entries": []`) {
		t.Fatalf("expected empty entries on a clean repo, got:\n%s", cleanDiff)
	}

	// qakit_verify on ai-overlay (no gates): passed=false with an explicit note.
	verifyText := toolText(t, responses[3])
	if !strings.Contains(verifyText, `"passed": false`) || !strings.Contains(verifyText, "no verification gates") {
		t.Fatalf("expected honest no-gates verify payload, got:\n%s", verifyText)
	}

	// Drift a managed file -> qakit_diff must show it with a unified diff.
	drifted := filepath.Join(dir, ".agents", "skills", "qa-quality-gates", "SKILL.md")
	if err := os.WriteFile(drifted, []byte("# edited by agent\n"), 0o644); err != nil {
		t.Fatalf("seed drift: %v", err)
	}
	driftResp := sendRequests(t, mkCall(5, "qakit_diff", map[string]any{"dir": dir}))
	if len(driftResp) != 1 {
		t.Fatalf("expected 1 response, got %d", len(driftResp))
	}
	driftText := toolText(t, driftResp[0])
	for _, want := range []string{".agents/skills/qa-quality-gates/SKILL.md", `"state": "modified"`, "--- a/", "+++ b/", "-# edited by agent", "+name: qa-quality-gates"} {
		if !strings.Contains(driftText, want) {
			t.Errorf("expected %q in drifted qakit_diff payload:\n%s", want, driftText)
		}
	}
}

func TestMCPRejectsUnknownToolArguments(t *testing.T) {
	dir := t.TempDir()

	mkCall := func(id int, name string, rawArgs string) string {
		return `{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"tools/call","params":{"name":"` + name + `","arguments":` + rawArgs + `}}`
	}

	responses := sendRequests(t,
		// Wrong field name (dryRun instead of dry_run) must be rejected, not silently ignored.
		mkCall(1, "qakit_init", `{"dir":"`+filepath.ToSlash(dir)+`","preset":"ai-overlay","dryRun":true}`),
		// Unknown field on a read-only tool must also be rejected.
		mkCall(2, "qakit_status", `{"dir":"`+filepath.ToSlash(dir)+`","verbose":true}`),
		// Unknown field on tools/call params itself must be rejected.
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"qakit_status","arguments":{"dir":"`+filepath.ToSlash(dir)+`"},"extra":true}}`,
	)

	if len(responses) != 3 {
		t.Fatalf("expected 3 responses, got %d", len(responses))
	}
	for i, r := range responses {
		if r.Error == nil || r.Error.Code != mcp.ErrCodeInvalidParams {
			t.Fatalf("call %d: expected invalid params error, got %+v", i+1, r.Error)
		}
		if !strings.Contains(r.Error.Message, "dryRun") && !strings.Contains(r.Error.Message, "verbose") && !strings.Contains(r.Error.Message, "extra") {
			t.Fatalf("call %d: expected unknown-field error naming the bad field, got: %s", i+1, r.Error.Message)
		}
	}

	// No files may be written when arguments were rejected.
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("expected no AGENTS.md after rejected init, stat err: %v", err)
	}
}

func TestMCPErrorHandling(t *testing.T) {
	responses := sendRequests(t,
		`not valid json`,
		`{"jsonrpc":"2.0","id":1,"method":"unknown/method"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"does_not_exist"}}`,
	)
	if len(responses) != 3 {
		t.Fatalf("expected 3 error responses, got %d", len(responses))
	}
	if responses[0].Error == nil || responses[0].Error.Code != mcp.ErrCodeParseError {
		t.Fatalf("expected parse error (-32700), got %+v", responses[0].Error)
	}
	if responses[1].Error == nil || responses[1].Error.Code != mcp.ErrCodeMethodNotFound {
		t.Fatalf("expected method not found (-32601), got %+v", responses[1].Error)
	}
	if responses[2].Error == nil || responses[2].Error.Code != mcp.ErrCodeInvalidParams {
		t.Fatalf("expected invalid params (-32602), got %+v", responses[2].Error)
	}
}

// The MCP spec reserves `_meta` in tools/call params (e.g. progressToken), so it
// must be accepted like Claude Code and other spec-compliant clients send it.
func TestMCPAcceptsMetaParam(t *testing.T) {
	dir := t.TempDir()

	responses := sendRequests(t,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"qakit_init","arguments":{"dir":"`+filepath.ToSlash(dir)+`","preset":"ai-overlay","adapters":["agy"],"dry_run":true},"_meta":{"progressToken":1}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"qakit_status","arguments":{"dir":"`+filepath.ToSlash(dir)+`"},"_meta":{"progressToken":"status-1"}}}`,
	)
	if len(responses) != 2 {
		t.Fatalf("expected 2 responses, got %d", len(responses))
	}
	for i, r := range responses {
		if r.Error != nil {
			t.Fatalf("call %d with _meta returned RPC error: %+v", i+1, r.Error)
		}
	}
}

// Every advertised tool schema must be a valid JSON Schema object so
// schema-validating clients do not reject the whole tools/list response.
func TestMCPToolSchemasAreObjects(t *testing.T) {
	responses := sendRequests(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if len(responses) != 1 || responses[0].Error != nil {
		t.Fatalf("tools/list failed: %+v", responses)
	}

	var result struct {
		Tools []struct {
			Name        string         `json:"name"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	raw, _ := json.Marshal(responses[0].Result)
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("unmarshal tools/list result: %v", err)
	}
	if len(result.Tools) == 0 {
		t.Fatal("expected tools in tools/list result")
	}
	for _, tool := range result.Tools {
		if tool.InputSchema["type"] != "object" {
			t.Errorf("tool %s: inputSchema.type = %v, want object", tool.Name, tool.InputSchema["type"])
		}
		if _, ok := tool.InputSchema["properties"]; !ok {
			t.Errorf("tool %s: inputSchema missing properties", tool.Name)
		}
		if tool.InputSchema["additionalProperties"] != false {
			t.Errorf("tool %s: inputSchema.additionalProperties = %v, want false", tool.Name, tool.InputSchema["additionalProperties"])
		}
	}
}

// MCP 2025-03-26 requires JSON-RPC batch support: an array line must produce a
// single batch response, and a notification-only batch must produce nothing.
func TestMCPJSONRPCBatchSupport(t *testing.T) {
	batch := `[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","id":2,"method":"tools/list"}]`
	notificationOnly := `[{"jsonrpc":"2.0","method":"notifications/initialized"}]`

	input := strings.NewReader(strings.Join([]string{batch, notificationOnly, `[not valid json`}, "\n") + "\n")
	var out bytes.Buffer
	srv := mcp.NewServer("0.4.4-test")
	if err := srv.Serve(input, &out); err != nil {
		t.Fatalf("Serve failed: %v", err)
	}

	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	// Notification-only batch produces no response, so only the batch response
	// and the parse error must appear.
	if len(lines) != 2 {
		t.Fatalf("expected 2 output lines (batch + parse error), got %d: %q", len(lines), lines)
	}

	// 1. Batch of two requests -> one line holding an array of two responses.
	var responses []mcp.Response
	if err := json.Unmarshal([]byte(lines[0]), &responses); err != nil {
		t.Fatalf("expected array batch response, got: %s", lines[0])
	}
	if len(responses) != 2 {
		t.Fatalf("expected 2 responses inside batch, got %d", len(responses))
	}
	for i, r := range responses {
		if r.Error != nil {
			t.Fatalf("batch response %d returned error: %+v", i, r.Error)
		}
	}

	// 2. A single-element batch must still answer with an array (JSON-RPC 2.0).
	var singleOut bytes.Buffer
	singleSrv := mcp.NewServer("0.4.4-test")
	if err := singleSrv.Serve(strings.NewReader(`[{"jsonrpc":"2.0","id":42,"method":"ping"}]`+"\n"), &singleOut); err != nil {
		t.Fatalf("Serve failed: %v", err)
	}
	singleLine := strings.TrimSpace(singleOut.String())
	if !strings.HasPrefix(singleLine, "[") || !strings.HasSuffix(singleLine, "]") {
		t.Fatalf("single-element batch must return an array response, got: %s", singleLine)
	}

	// 2. Notification-only batch -> no response; the next line is the parse error.
	var parseErrResp mcp.Response
	if err := json.Unmarshal([]byte(lines[1]), &parseErrResp); err != nil {
		t.Fatalf("expected single parse-error response, got: %s", lines[1])
	}
	if parseErrResp.Error == nil || parseErrResp.Error.Code != mcp.ErrCodeParseError {
		t.Fatalf("expected parse error, got %+v", parseErrResp.Error)
	}
}
