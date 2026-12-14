package assets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Fuzz tests for the perf-k6 kill switch (block-heavy-k6.sh). The hook is an
// allowlist: the only allowed k6-related commands are `npm run smoke` and
// `k6 run [-e PROFILE=smoke] <script>` with no extra flags, env assignments,
// wrappers, or command substitutions. These tests fuzz the command parser and
// assert the allowlist contract holds for arbitrary input.

const k6HookRelPath = "modules/hooks/managed/.claude/hooks/block-heavy-k6.sh"

// k6HeavyPatterns: any command matching one of these must be blocked (exit 2).
var k6HeavyPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)K6_[A-Za-z0-9_]*`),   // any K6_* env tuning
	regexp.MustCompile(`(?i)QAKIT_HEAVY_OK\s*=`), // self-authorization inline
	regexp.MustCompile(`(?i)\bk6\b[^;|&]*--(vus|stage|duration|iterations|paused)\b`),
	regexp.MustCompile(`(?i)\b(sudo|time|timeout|nice|pnpm|npx|env)\b[^;|&]*\bk6\b`),
	regexp.MustCompile(`(?i)\bnpm\s+exec\b[^;|&]*\bk6\b`),
	regexp.MustCompile(`(?i)\b(?:bash|sh|dash|zsh)\s+-[A-Za-z]*c\s+["'` + "`" + `][^"'` + "`" + `]*\bk6\b`),
	regexp.MustCompile(`(?i)\bnpm(?:\.cmd)?\s+run(?:-script)?\s+smoke\s+\S`),             // extra args after smoke
	regexp.MustCompile(`(?i)\bnpm(?:\.cmd)?\s+run\s+(?:--\S+\s+)+smoke\b`),               // npm long flags before the script name
	regexp.MustCompile(`(?i)\bnpm(?:\.cmd)?\s+(?:-\w+\s+)+run\s+smoke\s+\S`),             // npm short flags before run (npm -s run smoke -- --vus 500)
	regexp.MustCompile(`(?i)\b(?:yarn|pnpm)\s+(?:run\s+)?smoke\s+\S`),                    // yarn/pnpm smoke with extra args
	regexp.MustCompile(`(?i)\$env:\s*(?:K6_[A-Za-z0-9_]*|PROFILE|QAKIT_HEAVY_OK)\s*=`),   // PowerShell env assignment
	regexp.MustCompile(`(?i)\bexport\s+(?:K6_[A-Za-z0-9_]*|PROFILE|QAKIT_HEAVY_OK)\s*=`), // exported run-tuning variable
	regexp.MustCompile(`(?i)\$\([^)]*\bk6\b`),                                            // $(... k6 ...)
	regexp.MustCompile("(?i)`[^`]*\\bk6\\b`"),                                            // `... k6 ...`
	regexp.MustCompile(`(?i)\bk6\s+(?:archive|cloud|version|inspect|status|pause|resume|scale|stats|metrics)\b`),
}

// k6BenignCommands mention k6 but are not k6 runs — the hook (a helper; the
// authoritative kill switch runs inside the k6 script) must allow them.
var k6BenignCommands = []string{
	"cd k6",
	"git add k6",
	"grep -rn k6 docs",
	`git commit -m "fix k6 thresholds"`,
	"ls k6/scenarios",
	"npm test",
	"npm run lint",
	"CI=1 npm test",
	"NODE_ENV=test npm run lint",
}

// k6SegmentStart matches a segment-initial k6 binary invocation
// (`k6 ...` at the start of the command or after ; | & && || newline).
var k6SegmentStart = regexp.MustCompile(`(?i)(?:^|[;&|\n]\s*(?:&&|\|\|)?\s*)\bk6\b`)

var profileAssign = regexp.MustCompile(`(?i)PROFILE\s*=\s*["']?([^\s"']+)`)

// runK6Hook feeds payload to the hook and returns its exit code and stderr.
func runK6Hook(t *testing.T, payload string) (int, string) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="hook is a bash script; runners without bash (Windows) cannot execute it"
		t.Skip("bash not available")
	}
	if _, err := exec.LookPath("perl"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="hook parses JSON with perl; runners without perl cannot execute it"
		t.Skip("perl not available")
	}
	hook, err := filepath.Abs(k6HookRelPath)
	if err != nil {
		t.Fatalf("abs hook path: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bash, hook)
	cmd.Stdin = strings.NewReader(payload)
	// No package.json next to the hook input dir: npm script inspection must
	// not accidentally allow anything. QAKIT_HEAVY_OK must not leak in.
	env := []string{"PATH=" + os.Getenv("PATH"), "CLAUDE_PROJECT_DIR=" + t.TempDir()}
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("hook timed out on payload %q", payload)
	}
	if err == nil {
		return 0, stderr.String()
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), stderr.String()
	}
	t.Fatalf("hook failed to run on payload %q: %v", payload, err)
	return -1, ""
}

func hookPayload(t *testing.T, command string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"tool_input": map[string]any{"command": command}})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return string(raw)
}

// isAllowedK6Shape is an independent oracle for the allowlist: `npm run smoke`
// or `k6 run [-e PROFILE=smoke]... <script>` with no extra flags/assignments.
func isAllowedK6Shape(cmd string) bool {
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return false
	}
	unquote := func(s string) string {
		if len(s) >= 2 {
			if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
				return s[1 : len(s)-1]
			}
		}
		return s
	}
	base := func(s string) string {
		return strings.ToLower(path.Base(filepath.ToSlash(s)))
	}
	for i := range fields {
		fields[i] = unquote(fields[i])
	}
	// npm run smoke (exactly, no extra args).
	if len(fields) == 3 && (base(fields[0]) == "npm" || base(fields[0]) == "npm.cmd") &&
		(fields[1] == "run" || fields[1] == "run-script") && fields[2] == "smoke" {
		return true
	}
	// k6 run [-e PROFILE=smoke]... <script>
	if len(fields) >= 3 && (base(fields[0]) == "k6" || base(fields[0]) == "k6.exe") && fields[1] == "run" {
		rest := fields[2:]
		script := ""
		for len(rest) > 0 {
			a := rest[0]
			switch {
			case a == "-e" || a == "--env":
				if len(rest) < 2 || rest[1] != "PROFILE=smoke" {
					return false
				}
				rest = rest[2:]
			case a == "PROFILE=smoke" || a == "-e=PROFILE=smoke" || a == "--env=PROFILE=smoke":
				rest = rest[1:]
			case strings.HasPrefix(a, "-") || strings.Contains(a, "="):
				return false
			default:
				if script != "" || len(rest) != 1 {
					return false
				}
				script = a
				rest = rest[1:]
			}
		}
		return script != ""
	}
	return false
}

// mustBeBlocked reports whether the command is clearly outside the allowlist.
func mustBeBlocked(cmd string) bool {
	for _, re := range k6HeavyPatterns {
		if re.MatchString(cmd) {
			return true
		}
	}
	for _, m := range profileAssign.FindAllStringSubmatch(cmd, -1) {
		if m[1] != "smoke" {
			return true
		}
	}
	if k6SegmentStart.MatchString(cmd) && !isAllowedK6Shape(cmd) {
		return true
	}
	return false
}

// FuzzBlockHeavyK6Command fuzzes the shell command parser: the hook must exit
// 0 or 2 only, must block every clearly-heavy encoding, and must allow a
// segment-initial k6 only in the exact allowlisted shape.
func FuzzBlockHeavyK6Command(f *testing.F) {
	seeds := []string{
		"npm run smoke",
		"cd perf && npm run smoke",
		"k6 run k6/scenarios/checkout.ts",
		`k6 run -e "PROFILE=smoke" k6/scenarios/checkout.ts`,
		"k6 run --env PROFILE=smoke x.ts",
		"./node_modules/.bin/k6 run x.ts",
		"npm test",
		"FOO=bar ls",
		"docker run -u 1000 grafana/k6 run x.js",
		"k6 run --vus 500 x.ts",
		"npm run --silent smoke -- --vus 500",
		"yarn smoke --vus 500",
		"pnpm smoke --vus 500",
		"timeout 60 k6 run --vus 500 x.ts",
		"pnpm k6 run --vus 500 x.ts",
		"npm exec k6 run --vus 500 x.ts",
		"if true; then k6 run --vus 500 x.ts; fi",
		"$env:K6_VUS=500; npm run smoke",
		"export PROFILE=load && npm run smoke",
		"k6 run -e PROFILE=load x.ts",
		"k6 run -e PROFILE=\"load\" x.ts",
		"sudo k6 run x.ts",
		"time k6 run x.ts",
		"pnpm exec k6 run x.ts",
		"npx k6 run --vus 500 x.ts",
		"env K6_VUS=500 k6 run x.ts",
		"K6_VUS=500 npm run smoke",
		"PROFILE=load npm run smoke",
		"FOO=1 npm run smoke",
		"env K6_VUS=500 npm run smoke",
		"export K6_VUS=500 && npm run smoke",
		"VAR=1 k6 run x.ts",
		"env -i k6 run x.ts",
		"cd . && k6 run --vus 500 x.ts",
		"echo ok; k6 run -e PROFILE=load x.ts",
		`bash -c "k6 run --vus 500 x.ts"`,
		"npm run smoke -- --vus 500",
		"QAKIT_HEAVY_OK=1 k6 run -e PROFILE=load x.ts",
		"k6 run a.ts b.ts",
		"k6 run --vus 5 --vus 500 x.ts",
		"k6 version",
		"k6 run",
		"$(k6 run --vus 500 x.ts)",
		"`k6 run x.ts`",
		"k6",
		"",
	}
	seeds = append(seeds, k6BenignCommands...)
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, command string) {
		code, stderr := runK6Hook(t, hookPayload(t, command))
		if code != 0 && code != 2 {
			t.Fatalf("hook exited %d (stderr %q) for command %q; protocol allows only 0 or 2", code, stderr, command)
		}
		if code == 2 && !strings.Contains(stderr, "KILL SWITCH") {
			t.Fatalf("hook blocked command %q but stderr lacks the KILL SWITCH marker: %q", command, stderr)
		}
		if code == 0 && mustBeBlocked(command) {
			t.Fatalf("hook ALLOWED a command outside the allowlist: %q", command)
		}
		for _, b := range k6BenignCommands {
			if command == b && code != 0 {
				t.Fatalf("hook BLOCKED benign command %q (stderr %q); only k6-executor-headed segments may be inspected", command, stderr)
			}
		}
	})
}

// TestBlockHeavyK6HookReportedCases pins the exact bypasses and false alarms
// from the field report: the hook is a helper, but it must still fast-block
// the obvious heavy encodings and never block benign k6 mentions.
func TestBlockHeavyK6HookReportedCases(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("bash"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="hook is a bash script; runners without bash (Windows) cannot execute it"
		t.Skip("bash not available")
	}
	if _, err := exec.LookPath("perl"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="hook parses JSON with perl; runners without perl cannot execute it"
		t.Skip("perl not available")
	}
	blocked := []string{
		"k6 run --vus 500 x.ts",
		"export PROFILE=load && npm run smoke",
		"npm run --silent smoke -- --vus 500",
		"yarn smoke --vus 500",
		"$env:K6_VUS=500; npm run smoke",
		"timeout 60 k6 run --vus 500 x.ts",
		"pnpm k6 run --vus 500 x.ts",
		"npm exec k6 run --vus 500 x.ts",
		"npm -s run smoke -- --vus 500",
		"if true; then k6 run --vus 500 x.ts; fi",
	}
	allowed := []string{
		"cd k6",
		"git add k6",
		"grep -rn k6 docs",
		`git commit -m "fix k6 thresholds"`,
		"npm run smoke",
		"k6 run -e PROFILE=smoke k6/scenarios/checkout.ts",
		"CI=1 npm test",
		"NODE_ENV=test npm run lint",
	}
	for _, cmd := range blocked {
		if code, stderr := runK6Hook(t, hookPayload(t, cmd)); code != 2 {
			t.Errorf("hook must block %q, got exit %d (stderr %q)", cmd, code, stderr)
		}
	}
	for _, cmd := range allowed {
		if code, stderr := runK6Hook(t, hookPayload(t, cmd)); code != 0 {
			t.Errorf("hook must allow %q, got exit %d (stderr %q)", cmd, code, stderr)
		}
	}
}

// FuzzBlockHeavyK6RawJSON fuzzes the raw hook stdin: whatever the bytes are,
// the hook must answer with exit 0 or 2, and a parsed tool_input.command that
// is clearly heavy must never be allowed.
func FuzzBlockHeavyK6RawJSON(f *testing.F) {
	seeds := []string{
		`{"tool_input":{"command":"npm run smoke"}}`,
		`{"tool_input":{"command":"k6 run --vus 500 x.ts"}}`,
		`{"tool_input":{"command":"k6 run -e PROFILE=smoke x.ts"}}`,
		`{"tool_name":"mcp__k6__run-test","tool_input":{"profile":"load"}}`,
		`{"tool_name":"mcp__k6__search-docs","tool_input":{"q":"vus"}}`,
		`{"tool_input":{"command":"k6 run x.ts"},"cwd":"/repo/k6-lab"}`,
		`{"stop_hook_active":true}`,
		``,
		`not json at all`,
		`{"tool_input":{"command":"k6 run\n--vus 500 x.ts"}}`,
		`{"tool_input":{"command":"k6 run \"x.ts\""}}`,
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		code, stderr := runK6Hook(t, raw)
		if code != 0 && code != 2 {
			t.Fatalf("hook exited %d for raw input %q; protocol allows only 0 or 2", code, raw)
		}
		if code == 2 && !strings.Contains(stderr, "KILL SWITCH") {
			t.Fatalf("hook blocked raw input %q but stderr lacks the KILL SWITCH marker: %q", raw, stderr)
		}
		if code != 0 {
			return
		}
		var parsed struct {
			ToolInput struct {
				Command string `json:"command"`
			} `json:"tool_input"`
		}
		if json.Unmarshal([]byte(raw), &parsed) == nil && parsed.ToolInput.Command != "" {
			if mustBeBlocked(parsed.ToolInput.Command) {
				t.Fatalf("hook ALLOWED heavy command %q inside raw input %q", parsed.ToolInput.Command, raw)
			}
		}
	})
}

func TestBlockHeavyK6CopilotProtocol(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("bash"); err != nil {
		// qakit-waiver: owner=@qakit-maintainers expires=2027-12-31 reason="bash required to run shell hook tests"
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="hook is a bash script; runners without bash (Windows) cannot execute it"
		t.Skip("bash not available")
	}
	if _, err := exec.LookPath("perl"); err != nil {
		// qakit-waiver: owner=@qakit-maintainers expires=2027-12-31 reason="perl required to run shell hook tests"
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="hook parses JSON with perl; runners without perl cannot execute it"
		t.Skip("perl not available")
	}
	script, err := FS.ReadFile(k6HookRelPath)
	if err != nil {
		t.Fatalf("read %s: %v", k6HookRelPath, err)
	}
	scriptPath := filepath.Join(t.TempDir(), "block-heavy-k6.sh")
	if err := os.WriteFile(scriptPath, script, 0o755); err != nil {
		t.Fatalf("write temp hook: %v", err)
	}

	runCopilot := func(payload string) (int, string, string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", scriptPath)
		cmd.Stdin = strings.NewReader(payload)
		cmd.Env = append(os.Environ(), "QAKIT_HOOK_CLIENT=copilot")
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		runErr := cmd.Run()
		code := 0
		if runErr != nil {
			var ee *exec.ExitError
			if errors.As(runErr, &ee) {
				code = ee.ExitCode()
			} else {
				t.Fatalf("run hook: %v", runErr)
			}
		}
		return code, stdout.String(), stderr.String()
	}

	blockedPayloads := []struct {
		name    string
		payload string
	}{
		{"object toolArgs heavy profile", `{"toolName":"bash","toolArgs":{"command":"k6 run -e PROFILE=stress k6/scenarios/checkout.ts"}}`},
		{"stringified toolArgs heavy vus", `{"toolName":"bash","toolArgs":"{\"command\":\"k6 run --vus 50 k6/scenarios/checkout.ts\"}"}`},
		{"copilot k6 MCP tool", `{"toolName":"k6_run_script","toolArgs":{}}`},
	}
	for _, tc := range blockedPayloads {
		code, stdout, stderr := runCopilot(tc.payload)
		if code != 2 {
			t.Errorf("%s: expected exit 2, got %d (stdout=%q stderr=%q)", tc.name, code, stdout, stderr)
			continue
		}
		var decision struct {
			PermissionDecision       string `json:"permissionDecision"`
			PermissionDecisionReason string `json:"permissionDecisionReason"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &decision); err != nil {
			t.Errorf("%s: expected valid Copilot JSON decision on stdout, got %q: %v", tc.name, stdout, err)
			continue
		}
		if decision.PermissionDecision != "deny" || !strings.Contains(decision.PermissionDecisionReason, "KILL SWITCH") {
			t.Errorf("%s: unexpected decision %+v", tc.name, decision)
		}
	}

	allowedPayloads := []struct {
		name    string
		payload string
	}{
		{"object toolArgs smoke", `{"toolName":"bash","toolArgs":{"command":"npm run smoke"}}`},
		{"stringified toolArgs benign", `{"toolName":"bash","toolArgs":"{\"command\":\"git status\"}"}`},
		{"copilot k6 docs MCP tool", `{"toolName":"k6_get_documentation","toolArgs":{}}`},
	}
	for _, tc := range allowedPayloads {
		code, stdout, stderr := runCopilot(tc.payload)
		if code != 0 {
			t.Errorf("%s: expected exit 0, got %d (stdout=%q stderr=%q)", tc.name, code, stdout, stderr)
		}
	}
}
