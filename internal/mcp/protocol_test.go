package mcp_test

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/mcp"
)

// TestMCPVerifyGateHelper is not a real test: it is the gate process the
// progress/cancellation tests launch. The mode arrives after "--" because gates
// configured in .qakit.json carry no environment variables.
func TestMCPVerifyGateHelper(t *testing.T) {
	args := gateHelperArgs()
	if len(args) == 0 || args[0] != "qakit-mcp-gate" {
		return // regular suite run, not a gate child
	}
	switch mode := args[1]; mode {
	case "pass":
		// exit 0
	case "sleep":
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="MCP gate helper subprocess intentionally blocks for cancellation tests"
		time.Sleep(60 * time.Second)
	default:
		fmt.Fprintf(os.Stderr, "unknown gate helper mode %q\n", mode)
		os.Exit(3)
	}
}

func gateHelperArgs() []string {
	for i, arg := range os.Args {
		if arg == "--" {
			return os.Args[i+1:]
		}
	}
	return nil
}

func helperGate(t *testing.T, name, mode string) map[string]any {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	return map[string]any{
		"name":    name,
		"command": []string{exe, "-test.run=TestMCPVerifyGateHelper", "--", "qakit-mcp-gate", mode},
	}
}

// writeGatedRepo seeds a repository whose .qakit.json declares explicit gates, so
// verify runs real child processes without needing npm or a preset toolchain.
func writeGatedRepo(t *testing.T, gates ...map[string]any) string {
	t.Helper()
	dir := t.TempDir()
	payload := map[string]any{
		"schemaVersion": 1,
		"qakitVersion":  "0.9.9-test",
		"preset":        "api-only",
		"adapters":      []string{"agy"},
		"verify":        map[string]any{"gates": gates},
		"files":         map[string]any{},
	}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".qakit.json"), b, 0o644); err != nil {
		t.Fatalf("seed .qakit.json: %v", err)
	}
	// qakit_verify only runs custom gates committed at HEAD.
	gitCommitAll(t, dir)
	return filepath.ToSlash(dir)
}

// gitCommitAll initializes dir as a Git repository (if needed) and commits
// every file in it.
func gitCommitAll(t *testing.T, dir string) {
	t.Helper()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=qakit-test", "GIT_AUTHOR_EMAIL=qakit-test@example.com",
			"GIT_COMMITTER_NAME=qakit-test", "GIT_COMMITTER_EMAIL=qakit-test@example.com",
			"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		run("init", "-q", "-b", "main")
	}
	run("add", "-A")
	run("commit", "-q", "--allow-empty", "-m", "seed")
}

// metaField is the _meta fragment every stateless request carries.
var metaField = `"_meta":{"io.modelcontextprotocol/protocolVersion":"` + mcp.ProtocolVersion +
	`","io.modelcontextprotocol/clientCapabilities":{}}`

func statelessRequest(id int, method string, extra string) string {
	params := metaField
	if extra != "" {
		params = extra + "," + metaField
	}
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"%s","params":{%s}}`, id, method, params)
}

func statelessToolCall(id int, name, arguments, progressToken string) string {
	extra := fmt.Sprintf(`"name":%q,"arguments":%s`, name, arguments)
	if progressToken != "" {
		// The progress token lives in _meta next to the protocol fields.
		return fmt.Sprintf(
			`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{%s,"_meta":{"io.modelcontextprotocol/protocolVersion":%q,"io.modelcontextprotocol/clientCapabilities":{},"progressToken":%q}}}`,
			id, extra, mcp.ProtocolVersion, progressToken,
		)
	}
	return statelessRequest(id, "tools/call", extra)
}

func decodeResult(t *testing.T, resp mcp.Response, dst any) {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("unexpected RPC error: %+v", resp.Error)
	}
	raw, err := json.Marshal(resp.Result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Fatalf("unmarshal result %s: %v", raw, err)
	}
}

type envelope struct {
	ResultType string          `json:"resultType"`
	TTLMs      *int            `json:"ttlMs"`
	CacheScope string          `json:"cacheScope"`
	Meta       json.RawMessage `json:"_meta"`
}

func (e envelope) serverInfo(t *testing.T) (name, version string) {
	t.Helper()
	var meta struct {
		Info struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"io.modelcontextprotocol/serverInfo"`
	}
	if err := json.Unmarshal(e.Meta, &meta); err != nil {
		t.Fatalf("unmarshal result _meta %s: %v", e.Meta, err)
	}
	return meta.Info.Name, meta.Info.Version
}

// server/discover is how a client picks a revision before its first call, and how
// an older client probes a newer server.
func TestMCPDiscoverAdvertisesProtocolVersions(t *testing.T) {
	responses := sendRequests(t, statelessRequest(1, "server/discover", ""))
	if len(responses) != 1 {
		t.Fatalf("expected 1 response, got %d", len(responses))
	}

	var res struct {
		envelope
		SupportedVersions []string `json:"supportedVersions"`
		Capabilities      struct {
			Tools     map[string]any `json:"tools"`
			Resources map[string]any `json:"resources"`
			Prompts   map[string]any `json:"prompts"`
		} `json:"capabilities"`
		Instructions string `json:"instructions"`
	}
	decodeResult(t, responses[0], &res)

	if res.ResultType != "complete" {
		t.Errorf("resultType = %q, want complete", res.ResultType)
	}
	if len(res.SupportedVersions) < 2 || res.SupportedVersions[0] != mcp.ProtocolVersion {
		t.Fatalf("supportedVersions = %v, want newest first and at least two entries", res.SupportedVersions)
	}
	if !contains(res.SupportedVersions, "2025-03-26") {
		t.Errorf("expected the legacy revision to stay supported, got %v", res.SupportedVersions)
	}
	if res.TTLMs == nil || *res.TTLMs < 0 {
		t.Errorf("ttlMs = %v, want a caching hint", res.TTLMs)
	}
	if res.CacheScope != "public" {
		t.Errorf("cacheScope = %q, want public", res.CacheScope)
	}
	if name, version := res.serverInfo(t); name != "qakit" || version != "0.3.0-test" {
		t.Errorf("serverInfo = %s/%s, want qakit/0.3.0-test", name, version)
	}
	if res.Capabilities.Tools == nil || res.Capabilities.Resources == nil || res.Capabilities.Prompts == nil {
		t.Errorf("expected tools/resources/prompts capabilities, got %+v", res.Capabilities)
	}
	if !strings.Contains(res.Instructions, "qakit") {
		t.Errorf("expected usage instructions, got %q", res.Instructions)
	}

	// An older client may probe discover without any _meta: still answered.
	legacy := sendRequests(t, `{"jsonrpc":"2.0","id":2,"method":"server/discover"}`)
	if len(legacy) != 1 || legacy[0].Error != nil {
		t.Fatalf("legacy discover failed: %+v", legacy)
	}
}

// Stateless requests need no initialize handshake and get the mandatory result
// envelope (resultType + caching hints + server identity).
func TestMCPStatelessRequestNeedsNoHandshake(t *testing.T) {
	responses := sendRequests(t, statelessRequest(1, "tools/list", ""))
	if len(responses) != 1 {
		t.Fatalf("expected 1 response, got %d", len(responses))
	}

	var res struct {
		envelope
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	decodeResult(t, responses[0], &res)

	if res.ResultType != "complete" {
		t.Errorf("resultType = %q, want complete", res.ResultType)
	}
	if res.TTLMs == nil || *res.TTLMs <= 0 {
		t.Errorf("ttlMs = %v, want a positive caching hint on tools/list", res.TTLMs)
	}
	if res.CacheScope != "public" {
		t.Errorf("cacheScope = %q, want public", res.CacheScope)
	}
	if name, _ := res.serverInfo(t); name != "qakit" {
		t.Errorf("expected serverInfo in result _meta, got %s", res.Meta)
	}
	if len(res.Tools) == 0 {
		t.Fatal("expected tools in a stateless tools/list")
	}
}

// A 2025-11-25 client keeps the legacy envelope: it does not know resultType, and
// adding one would be noise at best.
func TestMCPIntermediateRevisionKeepsLegacyEnvelope(t *testing.T) {
	line := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2025-11-25"}}}`
	responses := sendRequests(t, line)
	if len(responses) != 1 || responses[0].Error != nil {
		t.Fatalf("tools/list failed: %+v", responses)
	}
	raw, _ := json.Marshal(responses[0].Result)
	if strings.Contains(string(raw), "resultType") || strings.Contains(string(raw), "ttlMs") {
		t.Fatalf("2025-11-25 must not receive the stateless envelope, got: %s", raw)
	}
	if !strings.Contains(string(raw), "qakit_verify") {
		t.Fatalf("expected tools in the legacy result, got: %s", raw)
	}
}

// An unknown revision is rejected with the versions the server does support, so a
// client can retry instead of guessing.
func TestMCPRejectsUnknownProtocolVersion(t *testing.T) {
	line := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`
	responses := sendRequests(t, line)
	if len(responses) != 1 {
		t.Fatalf("expected 1 response, got %d", len(responses))
	}
	if responses[0].Error == nil || responses[0].Error.Code != mcp.ErrCodeUnsupportedProtocolVersion {
		t.Fatalf("expected unsupported protocol version error, got %+v", responses[0].Error)
	}
	var data struct {
		Supported []string `json:"supported"`
		Requested string   `json:"requested"`
	}
	raw, _ := json.Marshal(responses[0].Error.Data)
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("unmarshal error data %s: %v", raw, err)
	}
	if !contains(data.Supported, mcp.ProtocolVersion) {
		t.Errorf("error must advertise the supported versions, got %v", data.Supported)
	}
	if data.Requested != "1900-01-01" {
		t.Errorf("requested = %q, want the bogus version echoed back", data.Requested)
	}
}

// A stateless request must carry its capabilities; without them it is malformed.
func TestMCPStatelessRequestRequiresClientCapabilities(t *testing.T) {
	line := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"` + mcp.ProtocolVersion + `"}}}`
	responses := sendRequests(t, line)
	if len(responses) != 1 {
		t.Fatalf("expected 1 response, got %d", len(responses))
	}
	if responses[0].Error == nil || responses[0].Error.Code != mcp.ErrCodeInvalidParams {
		t.Fatalf("expected invalid params, got %+v", responses[0].Error)
	}
	if !strings.Contains(responses[0].Error.Message, "clientCapabilities") {
		t.Errorf("expected the error to name the missing _meta field, got %q", responses[0].Error.Message)
	}
}

// ping was removed from the newest revision; legacy clients still use it.
func TestMCPPingOnlyForLegacyClients(t *testing.T) {
	responses := sendRequests(t,
		statelessRequest(1, "ping", ""),
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
	)
	if len(responses) != 2 {
		t.Fatalf("expected 2 responses, got %d", len(responses))
	}
	for _, resp := range responses {
		switch id := strings.TrimSpace(string(resp.ID)); id {
		case "1":
			if resp.Error == nil || resp.Error.Code != mcp.ErrCodeMethodNotFound {
				t.Errorf("stateless ping must be method-not-found, got %+v", resp.Error)
			}
		case "2":
			if resp.Error != nil {
				t.Errorf("legacy ping must still work, got %+v", resp.Error)
			}
		}
	}
}

// mcpClient drives the server over pipes, so a test can interact with a request
// that is still running: read its progress, cancel it, and issue other requests
// meanwhile.
type mcpClient struct {
	t   *testing.T
	in  *io.PipeWriter
	sig chan struct{}

	mu   sync.Mutex
	seen []map[string]json.RawMessage
}

func newMCPClient(t *testing.T, version string) *mcpClient {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()

	srv := mcp.NewServer(version)
	go func() {
		_ = srv.Serve(inR, outW)
		_ = outW.Close()
	}()

	client := &mcpClient{t: t, in: inW, sig: make(chan struct{}, 1)}
	go func() {
		dec := json.NewDecoder(outR)
		for {
			var frame map[string]json.RawMessage
			if err := dec.Decode(&frame); err != nil {
				return
			}
			client.mu.Lock()
			client.seen = append(client.seen, frame)
			client.mu.Unlock()
			select {
			case client.sig <- struct{}{}:
			default:
			}
		}
	}()
	t.Cleanup(func() { _ = inW.Close() })
	return client
}

func (c *mcpClient) send(line string) {
	c.t.Helper()
	if _, err := c.in.Write([]byte(line + "\n")); err != nil {
		c.t.Fatalf("write frame: %v", err)
	}
}

func (c *mcpClient) frames() []map[string]json.RawMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]map[string]json.RawMessage, len(c.seen))
	copy(out, c.seen)
	return out
}

func (c *mcpClient) dump() string {
	var b strings.Builder
	for _, f := range c.frames() {
		raw, _ := json.Marshal(f)
		b.WriteString(string(raw))
		b.WriteString("\n")
	}
	return b.String()
}

// waitFrame blocks until a matching frame arrives and returns it.
func (c *mcpClient) waitFrame(timeout time.Duration, what string, pred func(map[string]json.RawMessage) bool) map[string]json.RawMessage {
	c.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		for _, frame := range c.frames() {
			if pred(frame) {
				return frame
			}
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			c.t.Fatalf("timed out waiting for %s; frames so far:\n%s", what, c.dump())
		}
		select {
		case <-c.sig:
		case <-time.After(remaining):
		}
	}
}

// find returns the first matching frame without waiting, or nil.
func (c *mcpClient) find(pred func(map[string]json.RawMessage) bool) map[string]json.RawMessage {
	for _, frame := range c.frames() {
		if pred(frame) {
			return frame
		}
	}
	return nil
}

func frameMethod(frame map[string]json.RawMessage) string {
	var method string
	if raw, ok := frame["method"]; ok {
		_ = json.Unmarshal(raw, &method)
	}
	return method
}

func frameID(frame map[string]json.RawMessage) string {
	return strings.TrimSpace(string(frame["id"]))
}

func responseFor(id int) func(map[string]json.RawMessage) bool {
	want := fmt.Sprintf("%d", id)
	return func(frame map[string]json.RawMessage) bool {
		return frameMethod(frame) == "" && frameID(frame) == want
	}
}

func isProgress(frame map[string]json.RawMessage) bool {
	return frameMethod(frame) == "notifications/progress"
}

type progressFrame struct {
	ProgressToken json.RawMessage `json:"progressToken"`
	Progress      float64         `json:"progress"`
	Total         *float64        `json:"total"`
	Message       string          `json:"message"`
}

func decodeProgress(t *testing.T, frame map[string]json.RawMessage) progressFrame {
	t.Helper()
	var p progressFrame
	raw, _ := json.Marshal(frame["params"])
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("unmarshal progress params %s: %v", raw, err)
	}
	return p
}

// An agent must not be able to edit .qakit.json and run arbitrary commands via
// qakit_verify: custom gates that differ from HEAD are refused before any gate
// process starts.
func TestMCPVerifyRefusesUncommittedCustomGates(t *testing.T) {
	dir := writeGatedRepo(t, helperGate(t, "reviewed", "pass"))
	payload := map[string]any{
		"schemaVersion": 1,
		"qakitVersion":  "0.9.9-test",
		"preset":        "api-only",
		"adapters":      []string{"agy"},
		"verify":        map[string]any{"gates": []map[string]any{helperGate(t, "injected", "pass")}},
		"files":         map[string]any{},
	}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.FromSlash(dir), ".qakit.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}

	client := newMCPClient(t, "0.3.0-test")
	client.send(statelessToolCall(1, "qakit_verify", `{"dir":"`+dir+`"}`, "verify-injected"))
	resp := client.waitFrame(60*time.Second, "verify response", responseFor(1))
	raw, _ := json.Marshal(resp["result"])
	if !strings.Contains(string(raw), `"isError":true`) || !strings.Contains(string(raw), "not committed") {
		t.Fatalf("expected an uncommitted-gates tool error, got %s", raw)
	}
	for _, frame := range client.frames() {
		if isProgress(frame) {
			t.Fatalf("a gate started despite the refusal:\n%s", client.dump())
		}
	}
}

// qakit_verify accepts a tags array for parity with the CLI --tags flag: only
// gates tagged with any of the labels (plus all untagged gates) run, and an
// unknown tag is a tool error listing the available tags.
func TestMCPVerifyTagSelection(t *testing.T) {
	smoke := helperGate(t, "tests-smoke", "pass")
	smoke["tags"] = []string{"smoke"}
	regression := helperGate(t, "tests-regression", "pass")
	regression["tags"] = []string{"regression"}
	dir := writeGatedRepo(t, helperGate(t, "lint", "pass"), smoke, regression)

	client := newMCPClient(t, "0.3.0-test")
	client.send(statelessToolCall(1, "qakit_verify", `{"dir":"`+dir+`","tags":["smoke"]}`, "verify-tags"))
	resp := client.waitFrame(60*time.Second, "verify response", responseFor(1))
	raw, _ := json.Marshal(resp["result"])
	if strings.Contains(string(raw), `"isError":true`) {
		t.Fatalf("tagged verify must succeed, got %s", raw)
	}
	var toolRes struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &toolRes); err != nil || len(toolRes.Content) == 0 {
		t.Fatalf("cannot read the tool result text: %v\n%s", err, raw)
	}
	var vr struct {
		Tags            []string `json:"tags"`
		ConfiguredGates []string `json:"configuredGates"`
		SkippedGates    []string `json:"skippedGates"`
		Passed          bool     `json:"passed"`
	}
	if err := json.Unmarshal([]byte(toolRes.Content[0].Text), &vr); err != nil {
		t.Fatalf("cannot parse the verify result: %v\n%s", err, toolRes.Content[0].Text)
	}
	if !vr.Passed || strings.Join(vr.Tags, ",") != "smoke" ||
		strings.Join(vr.ConfiguredGates, ",") != "lint,tests-smoke" ||
		strings.Join(vr.SkippedGates, ",") != "tests-regression" {
		t.Fatalf("smoke selection must run lint+tests-smoke and skip tests-regression, got %+v", vr)
	}

	client.send(statelessToolCall(2, "qakit_verify", `{"dir":"`+dir+`","tags":["smok"]}`, "verify-badtag"))
	resp = client.waitFrame(60*time.Second, "verify response", responseFor(2))
	raw, _ = json.Marshal(resp["result"])
	if !strings.Contains(string(raw), `"isError":true`) || !strings.Contains(string(raw), "unknown tag") || !strings.Contains(string(raw), "smok") {
		t.Fatalf("unknown tag must be a tool error, got %s", raw)
	}
}

// qakit_verify runs for minutes, so it must report progress instead of leaving the
// client with a silent blocking call.
func TestMCPVerifyStreamsProgress(t *testing.T) {
	dir := writeGatedRepo(t, helperGate(t, "one", "pass"), helperGate(t, "two", "pass"))
	client := newMCPClient(t, "0.3.0-test")

	client.send(statelessToolCall(1, "qakit_verify", `{"dir":"`+dir+`"}`, "verify-1"))
	resp := client.waitFrame(120*time.Second, "verify response", responseFor(1))
	if resp["error"] != nil {
		raw, _ := json.Marshal(resp["error"])
		t.Fatalf("verify returned an RPC error: %s", raw)
	}

	var result struct {
		envelope
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	raw, _ := json.Marshal(resp["result"])
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("unmarshal tool result: %v", err)
	}
	if len(result.Content) != 1 {
		t.Fatalf("expected a text payload, got %s", raw)
	}
	payload := result.Content[0].Text
	if !strings.Contains(payload, `"passed": true`) {
		t.Fatalf("expected a passing verify payload, got:\n%s", payload)
	}
	if result.ResultType != "complete" {
		t.Errorf("resultType = %q, want complete", result.ResultType)
	}

	var progress []progressFrame
	for _, frame := range client.frames() {
		if isProgress(frame) {
			progress = append(progress, decodeProgress(t, frame))
		}
	}
	if len(progress) < 5 {
		t.Fatalf("expected progress notifications for every gate run, got %d:\n%s", len(progress), client.dump())
	}
	// 2 gates x 2 rounds: the total must be announced, and progress must never
	// go backwards (the spec requires strictly increasing values).
	wantTotal := 4.0
	for i, p := range progress {
		var token string
		if err := json.Unmarshal(p.ProgressToken, &token); err != nil || token != "verify-1" {
			t.Fatalf("progress %d: token = %s, want verify-1", i, p.ProgressToken)
		}
		if p.Total == nil || *p.Total != wantTotal {
			t.Fatalf("progress %d: total = %v, want %v", i, p.Total, wantTotal)
		}
		if i > 0 && p.Progress <= progress[i-1].Progress {
			t.Fatalf("progress %d went backwards: %v after %v", i, p.Progress, progress[i-1].Progress)
		}
		if p.Message == "" {
			t.Errorf("progress %d has no message; clients cannot tell what is running", i)
		}
	}
	if last := progress[len(progress)-1]; last.Progress != wantTotal {
		t.Fatalf("final progress = %v, want %v (all runs finished)", last.Progress, wantTotal)
	}

	// Progress must stop once the call completed.
	before := 0
	for _, frame := range client.frames() {
		if isProgress(frame) {
			before++
		}
	}
	client.send(`{"jsonrpc":"2.0","id":9,"method":"ping"}`)
	client.waitFrame(30*time.Second, "ping response", responseFor(9))
	after := 0
	for _, frame := range client.frames() {
		if isProgress(frame) {
			after++
		}
	}
	if after != before {
		t.Fatalf("progress notifications kept arriving after completion (%d -> %d):\n%s", before, after, client.dump())
	}
}

// The whole point: a running verify must not block the connection. Another
// request is answered while it runs, and notifications/cancelled stops it without
// a response for the cancelled id.
func TestMCPVerifyDoesNotBlockServerAndHonoursCancellation(t *testing.T) {
	dir := writeGatedRepo(t, helperGate(t, "slow", "sleep"))
	client := newMCPClient(t, "0.3.0-test")

	client.send(statelessToolCall(1, "qakit_verify", `{"dir":"`+dir+`"}`, "verify-slow"))
	// The first progress notification proves verify is running.
	first := client.waitFrame(120*time.Second, "first progress notification", isProgress)
	if p := decodeProgress(t, first); p.Progress != 0 {
		t.Fatalf("first progress = %v, want 0 (plan)", p.Progress)
	}

	// While verify blocks on a 60s gate, the connection keeps answering.
	client.send(statelessRequest(2, "tools/list", ""))
	listResp := client.waitFrame(30*time.Second, "tools/list while verify runs", responseFor(2))
	if listResp["error"] != nil {
		raw, _ := json.Marshal(listResp["error"])
		t.Fatalf("tools/list returned an error: %s", raw)
	}
	if got := client.find(responseFor(1)); got != nil {
		t.Fatal("verify answered before the concurrent tools/list; requests are still serialized")
	}

	// Cancel the verify: the gate process must be killed and the request must
	// never get a response (the spec forbids one).
	client.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1,"reason":"test cancelled the gate"}}`)
	client.send(`{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"` + mcp.ProtocolVersion + `","io.modelcontextprotocol/clientCapabilities":{}}}}`)
	client.waitFrame(30*time.Second, "post-cancel tools/list", responseFor(3))

	// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="observe quiet window to verify cancelled MCP request emits no late response"
	time.Sleep(500 * time.Millisecond)
	for _, frame := range client.frames() {
		if frameMethod(frame) == "" && frameID(frame) == "1" {
			raw, _ := json.Marshal(frame)
			t.Fatalf("a cancelled request must not be answered, got: %s", raw)
		}
	}
}

// waitFrame with a zero timeout is used above to check a frame is absent: make
// that intent explicit and non-fatal.
func TestMCPCancelledRequestWithoutProgressToken(t *testing.T) {
	dir := writeGatedRepo(t, helperGate(t, "slow", "sleep"))
	client := newMCPClient(t, "0.3.0-test")

	// No progress token: the client cannot watch the gate, so cancellation is its
	// only escape hatch.
	client.send(statelessToolCall(1, "qakit_verify", `{"dir":"`+dir+`"}`, ""))
	// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="allow stateless MCP verify gate to start before sending cancellation"
	time.Sleep(700 * time.Millisecond)
	client.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"1"}}`)
	client.send(`{"jsonrpc":"2.0","id":2,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"` + mcp.ProtocolVersion + `","io.modelcontextprotocol/clientCapabilities":{}}}}`)
	client.waitFrame(30*time.Second, "discover after cancel", responseFor(2))
	for _, frame := range client.frames() {
		if isProgress(frame) {
			t.Fatalf("no progress token was sent, yet a progress notification arrived:\n%s", client.dump())
		}
	}
}

func TestMCPEmptyBatchAndMissingMethodReturnInvalidRequest(t *testing.T) {
	emptyBatch := sendRequests(t, `[]`)
	if len(emptyBatch) != 1 || emptyBatch[0].Error == nil || emptyBatch[0].Error.Code != mcp.ErrCodeInvalidRequest {
		t.Fatalf("expected ErrCodeInvalidRequest for empty batch, got %+v", emptyBatch)
	}
	missingMethod := sendRequests(t, `{"jsonrpc":"2.0","id":1}`)
	if len(missingMethod) != 1 || missingMethod[0].Error == nil || missingMethod[0].Error.Code != mcp.ErrCodeInvalidRequest {
		t.Fatalf("expected ErrCodeInvalidRequest for missing method, got %+v", missingMethod)
	}
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

// qakit_gen generates one convention-following test file inside the target
// repository; the path cannot escape the repository and an existing file is
// refused unless force=true.
func TestMCPGenTest(t *testing.T) {
	dir := t.TempDir()
	payload := map[string]any{
		"schemaVersion": 2,
		"qakitVersion":  "0.9.9-test",
		"preset":        "web-e2e",
		"adapters":      []string{"agy"},
		"files":         map[string]any{},
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, ".qakit.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	slash := filepath.ToSlash(dir)

	client := newMCPClient(t, "0.3.0-test")
	client.send(statelessToolCall(1, "qakit_gen", `{"dir":"`+slash+`","path":"tests/api/login.spec.ts"}`, "gen-1"))
	resp := client.waitFrame(60*time.Second, "gen response", responseFor(1))
	raw, _ := json.Marshal(resp["result"])
	if strings.Contains(string(raw), `"isError":true`) {
		t.Fatalf("gen must succeed, got %s", raw)
	}
	var genRes struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &genRes); err != nil || len(genRes.Content) == 0 {
		t.Fatalf("cannot read the tool result text: %v\n%s", err, raw)
	}
	var gr struct {
		Action   string `json:"action"`
		Path     string `json:"path"`
		TestName string `json:"testName"`
		Preset   string `json:"preset"`
	}
	if err := json.Unmarshal([]byte(genRes.Content[0].Text), &gr); err != nil {
		t.Fatalf("cannot parse the gen result: %v\n%s", err, genRes.Content[0].Text)
	}
	if gr.Action != "create" || gr.Path != "tests/api/login.spec.ts" || gr.TestName != "login" || gr.Preset != "web-e2e" {
		t.Fatalf("unexpected gen result: %+v", gr)
	}
	data, err := os.ReadFile(filepath.Join(dir, "tests", "api", "login.spec.ts"))
	if err != nil || !strings.Contains(string(data), "src/fixtures/test.js") {
		t.Fatalf("generated file missing the fixture import: %v\n%s", err, data)
	}

	// Existing file without force -> tool error, file untouched.
	client.send(statelessToolCall(2, "qakit_gen", `{"dir":"`+slash+`","path":"tests/api/login.spec.ts"}`, "gen-2"))
	resp = client.waitFrame(60*time.Second, "gen response", responseFor(2))
	raw, _ = json.Marshal(resp["result"])
	if !strings.Contains(string(raw), `"isError":true`) || !strings.Contains(string(raw), "already exists") {
		t.Fatalf("existing file must be refused without force, got %s", raw)
	}

	// Path escape is refused by the engine.
	client.send(statelessToolCall(3, "qakit_gen", `{"dir":"`+slash+`","path":"../evil.spec.ts"}`, "gen-3"))
	resp = client.waitFrame(60*time.Second, "gen response", responseFor(3))
	raw, _ = json.Marshal(resp["result"])
	if !strings.Contains(string(raw), `"isError":true`) || !strings.Contains(string(raw), "inside the repository") {
		t.Fatalf("escaping path must be refused, got %s", raw)
	}

	// dry_run reports the plan without writing.
	client.send(statelessToolCall(4, "qakit_gen", `{"dir":"`+slash+`","path":"tests/dry.spec.ts","dry_run":true}`, "gen-4"))
	resp = client.waitFrame(60*time.Second, "gen response", responseFor(4))
	raw, _ = json.Marshal(resp["result"])
	if strings.Contains(string(raw), "isError") || !strings.Contains(string(raw), "dryRun") || !strings.Contains(string(raw), "true") {
		t.Fatalf("dry-run must succeed in JSON, got %s", raw)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "tests", "dry.spec.ts")); !os.IsNotExist(statErr) {
		t.Fatal("dry_run must not write the file")
	}
}
