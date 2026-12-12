package mcp_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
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
	sortResponsesByID(responses)
	return responses
}

// sortResponsesByID restores request order: requests are answered concurrently,
// so responses may arrive in any order (JSON-RPC lets clients correlate by id).
// Requests without an id (parse errors) sort first.
func sortResponsesByID(responses []mcp.Response) {
	sort.SliceStable(responses, func(i, j int) bool {
		return responseIDKey(responses[i]) < responseIDKey(responses[j])
	})
}

func responseIDKey(resp mcp.Response) int {
	raw := strings.TrimSpace(string(resp.ID))
	if raw == "" || raw == "null" {
		return -1
	}
	if id, err := strconv.Atoi(raw); err == nil {
		return id
	}
	var asString string
	if err := json.Unmarshal([]byte(raw), &asString); err == nil {
		if id, err := strconv.Atoi(asString); err == nil {
			return id
		}
		return 1 << 30
	}
	return 1 << 30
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
	for _, want := range []string{"qakit_doctor", "qakit_status", "qakit_init", "qakit_sync", "qakit_add", "qakit_remove", "qakit_diff", "qakit_overlay_status", "qakit_list", `"readOnlyHint":true`, `"destructiveHint":true`} {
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

// callTool performs a single tools/call and returns its response. Requests run
// concurrently, so a step that depends on an earlier call's on-disk effect must
// await it — exactly what a real MCP client does.
func callTool(t *testing.T, name string, args map[string]any) mcp.Response {
	t.Helper()
	params := map[string]any{"name": name}
	if args != nil {
		params["arguments"] = args
	}
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  params,
	})
	responses := sendRequests(t, string(payload))
	if len(responses) != 1 {
		t.Fatalf("expected 1 response for %s, got %d", name, len(responses))
	}
	return responses[0]
}

func TestMCPToolsCallLifecycle(t *testing.T) {
	dir := t.TempDir()

	steps := []struct {
		name string
		args map[string]any
	}{
		{"qakit_init", map[string]any{"dir": dir, "preset": "ai-overlay", "adapters": []string{"agy"}, "dry_run": true}},
		{"qakit_init", map[string]any{"dir": dir, "preset": "ai-overlay", "adapters": []string{"agy"}, "dry_run": false}},
		{"qakit_add", map[string]any{"dir": dir, "modules": []string{"mcp-config"}}},
		{"qakit_status", map[string]any{"dir": dir}},
		{"qakit_sync", map[string]any{"dir": dir, "dry_run": true}},
		{"qakit_doctor", map[string]any{"tools": []string{"git"}}},
	}
	var statusResp mcp.Response
	for i, step := range steps {
		resp := callTool(t, step.name, step.args)
		if resp.Error != nil {
			t.Fatalf("step %d (%s) returned RPC error: %+v", i+1, step.name, resp.Error)
		}
		if step.name == "qakit_status" {
			statusResp = resp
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
	statusBytes, _ := json.Marshal(statusResp.Result)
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
	)
	if len(responses) != 1 || responses[0].Error != nil {
		t.Fatalf("qakit_init failed: %+v", responses)
	}

	// qakit_list: catalog with presets, modules, adapters.
	listText := toolText(t, callTool(t, "qakit_list", nil))
	for _, want := range []string{`"presets"`, `"ai-overlay"`, `"web-e2e"`, `"modules"`, `"ci-pipeline"`, `"adapters"`, `"agy"`} {
		if !strings.Contains(listText, want) {
			t.Errorf("expected %q in qakit_list payload:\n%s", want, listText)
		}
	}

	// qakit_diff on a clean repo: no entries.
	cleanDiff := toolText(t, callTool(t, "qakit_diff", map[string]any{"dir": dir}))
	if !strings.Contains(cleanDiff, `"entries": []`) {
		t.Fatalf("expected empty entries on a clean repo, got:\n%s", cleanDiff)
	}

	// qakit_verify on ai-overlay (no gates): passed=false with an explicit note.
	verifyText := toolText(t, callTool(t, "qakit_verify", map[string]any{"dir": dir}))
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

// qakit_verify must advertise the gate-selection and fail-fast inputs, so an
// agent can debug one gate (and stop at the first failure) instead of only
// re-running the whole suite.
func TestMCPVerifyToolSchemaExposesDebugInputs(t *testing.T) {
	responses := sendRequests(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if len(responses) != 1 || responses[0].Error != nil {
		t.Fatalf("tools/list failed: %+v", responses)
	}

	var result struct {
		Tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Properties map[string]any `json:"properties"`
			} `json:"inputSchema"`
		} `json:"tools"`
	}
	raw, _ := json.Marshal(responses[0].Result)
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("unmarshal tools/list result: %v", err)
	}

	var props map[string]any
	for _, tool := range result.Tools {
		if tool.Name == "qakit_verify" {
			props = tool.InputSchema.Properties
		}
	}
	if props == nil {
		t.Fatalf("qakit_verify tool not advertised")
	}
	failFast, ok := props["fail_fast"].(map[string]any)
	if !ok || failFast["type"] != "boolean" {
		t.Fatalf("qakit_verify.fail_fast schema = %v, want a boolean", props["fail_fast"])
	}
	gates, ok := props["gates"].(map[string]any)
	if !ok || gates["type"] != "array" {
		t.Fatalf("qakit_verify.gates schema = %v, want an array", props["gates"])
	}
	items, ok := gates["items"].(map[string]any)
	if !ok || items["type"] != "string" {
		t.Fatalf("qakit_verify.gates.items = %v, want string items", gates["items"])
	}
}

func TestMCPOverlayStatusOffline(t *testing.T) {
	// 1. Repo without an overlay is a normal state: a plain result with
	//    configured=false, neither an RPC error nor a tool error.
	noOverlayDir := t.TempDir()
	initResp := callTool(t, "qakit_init", map[string]any{
		"dir":      noOverlayDir,
		"preset":   "ai-overlay",
		"adapters": []string{"agy"},
	})
	if initResp.Error != nil {
		t.Fatalf("qakit_init failed: %+v", initResp.Error)
	}
	errResp := callTool(t, "qakit_overlay_status", map[string]any{"dir": noOverlayDir})
	if errResp.Error != nil {
		t.Fatalf("unexpected RPC error: %+v", errResp.Error)
	}
	errBytes, _ := json.Marshal(errResp.Result)
	if strings.Contains(string(errBytes), `"isError":true`) || !strings.Contains(string(errBytes), `\"configured\": false`) {
		t.Fatalf("expected a configured=false result for repo without overlay, got: %s", string(errBytes))
	}

	// 2. Repo with a pinned remote Git overlay succeeds strictly offline (unreachable host proves zero network fetch).
	pinnedDir := t.TempDir()
	const commit = "0123456789abcdef0123456789abcdef01234567"
	const source = "https://127.0.0.1:1/acme/qa-overlay.git#main"
	manifestJSON := `{"schemaVersion":1,"qakitVersion":"0.10.0","preset":"ai-overlay","adapters":["agy"],"overlay":"` + source + `","files":{}}`
	lockJSON := `{"schemaVersion":1,"overlay":{"source":"` + source + `","commit":"` + commit + `","resolvedAt":"2026-12-12T15:00:00Z"}}`
	if err := os.WriteFile(filepath.Join(pinnedDir, ".qakit.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("write .qakit.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pinnedDir, ".qakit.overlay.lock"), []byte(lockJSON), 0o644); err != nil {
		t.Fatalf("write .qakit.overlay.lock: %v", err)
	}

	resp := callTool(t, "qakit_overlay_status", map[string]any{"dir": pinnedDir})
	if resp.Error != nil {
		t.Fatalf("qakit_overlay_status returned RPC error: %+v", resp.Error)
	}
	resBytes, _ := json.Marshal(resp.Result)
	resStr := string(resBytes)
	if strings.Contains(resStr, `"isError":true`) {
		t.Fatalf("expected offline success, got error: %s", resStr)
	}
	for _, want := range []string{commit, `\"lockfilePresent\": true`, source, `\"configured\": true`} {
		if !strings.Contains(resStr, want) {
			t.Errorf("expected %q in qakit_overlay_status result: %s", want, resStr)
		}
	}
	if strings.Contains(resStr, `\"checked\": true`) {
		t.Errorf("qakit_overlay_status must stay offline (checked must not be true): %s", resStr)
	}
}

func TestMCPListRejectsUnknownArgsAndServerDiscoverWorksWithoutClientCapabilities(t *testing.T) {
	// 1. qakit_list rejects unknown properties per additionalProperties: false.
	resp := callTool(t, "qakit_list", map[string]any{"unexpected": true})
	if resp.Error == nil || resp.Error.Code != mcp.ErrCodeInvalidParams {
		t.Fatalf("expected ErrCodeInvalidParams for qakit_list unknown arg, got %+v", resp)
	}

	// 2. server/discover succeeds even with stateless protocolVersion and no clientCapabilities.
	srv := mcp.NewServer("1.0.0")
	req := `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"protocolVersion":"` + mcp.ProtocolVersion + `"}}}` + "\n"
	var out bytes.Buffer
	if err := srv.Serve(strings.NewReader(req), &out); err != nil {
		t.Fatalf("Serve failed: %v", err)
	}
	var discResp mcp.Response
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &discResp); err != nil {
		t.Fatalf("unmarshal discover response: %v (raw: %s)", err, out.String())
	}
	if discResp.Error != nil {
		t.Fatalf("server/discover must succeed without clientCapabilities, got error: %+v", discResp.Error)
	}
}

func TestMCPAuditTool(t *testing.T) {
	dir := t.TempDir()
	content := `test.skip("unwaived", () => {});
// qakit-waiver: owner=@alice expires=2099-12-31 reason="long-term test"
it.skip("waived", () => {});
`
	if err := os.WriteFile(filepath.Join(dir, "sample.spec.ts"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	resp := callTool(t, "qakit_audit", map[string]any{"dir": dir})
	if resp.Error != nil {
		t.Fatalf("qakit_audit RPC error: %+v", resp.Error)
	}
	raw, _ := json.Marshal(resp.Result)
	resStr := string(raw)
	for _, want := range []string{`\"passed\": false`, `\"unwaived\": 1`, `\"waived\": 1`, `sample.spec.ts`} {
		if !strings.Contains(resStr, want) {
			t.Errorf("expected %q in qakit_audit result: %s", want, resStr)
		}
	}

	// Unknown argument must be rejected per additionalProperties: false.
	bad := callTool(t, "qakit_audit", map[string]any{"unknown": 1})
	if bad.Error == nil || bad.Error.Code != mcp.ErrCodeInvalidParams {
		t.Fatalf("expected ErrCodeInvalidParams for unknown qakit_audit arg, got %+v", bad)
	}
}

// Clients that always probe resources/templates/list must get an empty list,
// not "method not found", since the server declares the resources capability.
func TestMCPResourceTemplatesListIsEmpty(t *testing.T) {
	responses := sendRequests(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/templates/list"}`,
	)
	if len(responses) != 2 {
		t.Fatalf("expected 2 responses, got %d", len(responses))
	}
	if responses[1].Error != nil {
		t.Fatalf("resources/templates/list returned an error: %+v", responses[1].Error)
	}
	raw, _ := json.Marshal(responses[1].Result)
	if !strings.Contains(string(raw), `"resourceTemplates":[]`) {
		t.Fatalf("expected an empty resourceTemplates array, got %s", raw)
	}
}

// qakit_audit honors the repository baseline by default and reports every
// finding with no_baseline=true.
func TestMCPAuditNoBaseline(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.spec.ts"), []byte("test.skip(\"old\", () => {});\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseline := `{"schemaVersion":1,"entries":[{"path":"a.spec.ts","rule":"skip-test","snippet":"test.skip(\"old\", () => {});","count":1}]}`
	if err := os.WriteFile(filepath.Join(dir, ".qakit.audit-baseline.json"), []byte(baseline), 0o644); err != nil {
		t.Fatal(err)
	}

	withBaseline, _ := json.Marshal(callTool(t, "qakit_audit", map[string]any{"dir": dir}).Result)
	if !strings.Contains(string(withBaseline), `\"passed\": true`) || !strings.Contains(string(withBaseline), `\"baselined\": 1`) {
		t.Fatalf("baselined audit should pass: %s", withBaseline)
	}
	without, _ := json.Marshal(callTool(t, "qakit_audit", map[string]any{"dir": dir, "no_baseline": true}).Result)
	if !strings.Contains(string(without), `\"passed\": false`) || !strings.Contains(string(without), `\"unwaived\": 1`) {
		t.Fatalf("no_baseline audit should report the finding: %s", without)
	}
}
