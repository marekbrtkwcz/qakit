package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTraceCommandPlainJSONAndStrict(t *testing.T) {
	dir := t.TempDir()
	planPath := filepath.Join(dir, "docs", "test-plans", "login.md")
	if err := os.MkdirAll(filepath.Dir(planPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(planPath, []byte("- CP-001 login works\n- NB-001 invalid password\n"), 0o644); err != nil {
		t.Fatalf("write plan: %v", err)
	}
	testPath := filepath.Join(dir, "tests", "login.spec.ts")
	if err := os.MkdirAll(filepath.Dir(testPath), 0o755); err != nil {
		t.Fatalf("mkdir tests: %v", err)
	}
	if err := os.WriteFile(testPath, []byte(`test("CP-001 login works", () => {});`), 0o644); err != nil {
		t.Fatalf("write test: %v", err)
	}

	// Default mode passes because CP-001 is covered (NB-001 is warning only).
	var out bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"trace", "--dir", dir, "--plain"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("trace plain failed: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Traceability check passed") || !strings.Contains(out.String(), "NB-001") {
		t.Errorf("unexpected trace output:\n%s", out.String())
	}

	// Strict mode fails with exit code 2 because NB-001 is uncovered.
	var strictOut bytes.Buffer
	cmdStrict := NewRootCmd()
	cmdStrict.SetOut(&strictOut)
	cmdStrict.SetErr(&strictOut)
	cmdStrict.SetArgs([]string{"trace", "--dir", dir, "--strict", "--json"})
	err := cmdStrict.Execute()
	if ExitCodeOf(err) != ExitCodeDrift {
		t.Fatalf("expected exit code %d, got %d (err=%v)\n%s", ExitCodeDrift, ExitCodeOf(err), err, strictOut.String())
	}
	if !strings.Contains(strictOut.String(), `"passed": false`) {
		t.Errorf("expected JSON passed=false:\n%s", strictOut.String())
	}
}

func TestReportCommandWithJUnitFlag(t *testing.T) {
	dir := t.TempDir()
	junitFile := filepath.Join(dir, "results.xml")
	xmlBody := `<testsuites><testsuite name="ui"><testcase classname="cart.spec.ts" name="adds item" time="0.8"/><testcase classname="cart.spec.ts" name="adds item" time="1.1"><failure message="timeout"/></testcase></testsuite></testsuites>`
	if err := os.WriteFile(junitFile, []byte(xmlBody), 0o644); err != nil {
		t.Fatalf("write junit: %v", err)
	}

	var out bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"report", "--dir", dir, "--junit", junitFile, "--plain"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report --junit failed: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "FLAKY  cart.spec.ts > adds item") {
		t.Errorf("expected flaky case in output:\n%s", out.String())
	}
}

func TestAuditRecursiveWritesSARIF(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	rootManifest := `{"schemaVersion":1,"qakitVersion":"1.6.1","preset":"ai-overlay","adapters":["agy"],"workspaces":["services/*"],"files":{}}`
	wsManifest := `{"schemaVersion":1,"qakitVersion":"1.6.1","preset":"ai-overlay","adapters":["agy"],"files":{}}`
	if err := os.WriteFile(filepath.Join(root, ".qakit.json"), []byte(rootManifest), 0o644); err != nil {
		t.Fatalf("write root manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".qakit.json"), []byte(wsManifest), 0o644); err != nil {
		t.Fatalf("write ws manifest: %v", err)
	}

	sarifPath := filepath.Join(root, "mono.sarif")
	var out bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"audit", "--recursive", "--dir", root, "--sarif", sarifPath, "--plain"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("audit --recursive --sarif failed: %v\n%s", err, out.String())
	}
	raw, err := os.ReadFile(sarifPath)
	if err != nil {
		t.Fatalf("read sarif: %v", err)
	}
	if !strings.Contains(string(raw), `"version": "2.1.0"`) {
		t.Errorf("unexpected SARIF content:\n%s", string(raw))
	}
}

func TestAuditExplainFlagPrintsInlineFixGuidance(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "e2e", "checkout.spec.ts")
	if err := os.MkdirAll(filepath.Dir(spec), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(spec, []byte("test('slow', async ({ page }) => { await page.waitForTimeout(1000); });\n"), 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}

	var out bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"audit", "--dir", dir, "--explain", "--plain"})
	err := cmd.Execute()
	if ExitCodeOf(err) != ExitCodeDrift {
		t.Fatalf("expected exit code %d, got %d (err=%v)\n%s", ExitCodeDrift, ExitCodeOf(err), err, out.String())
	}
	if !strings.Contains(out.String(), "hard-sleep") || !strings.Contains(out.String(), "fix: Await an explicit condition") {
		t.Errorf("expected inline fix guidance in output:\n%s", out.String())
	}
}

func TestCheckRunsTraceStageWithFlag(t *testing.T) {
	dir := t.TempDir()
	planPath := filepath.Join(dir, "docs", "test-plans", "flow.md")
	if err := os.MkdirAll(filepath.Dir(planPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(planPath, []byte("- CP-001 critical flow\n"), 0o644); err != nil {
		t.Fatalf("write plan: %v", err)
	}

	var out bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"check", "--dir", dir, "--trace", "--skip-doctor", "--skip-status", "--skip-audit", "--skip-verify", "--plain"})
	err := cmd.Execute()
	if ExitCodeOf(err) != ExitCodeDrift {
		t.Fatalf("expected exit code %d when CP-001 is uncovered, got %d (err=%v)\n%s", ExitCodeDrift, ExitCodeOf(err), err, out.String())
	}
	if !strings.Contains(out.String(), "trace") || !strings.Contains(out.String(), "1 uncovered") {
		t.Errorf("expected trace stage failure in check output:\n%s", out.String())
	}
}

func TestDoctorEnvAndReportPyramidCLI(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte("TEST_PRESENT=1\nTEST_MISSING=\n"), 0o644); err != nil {
		t.Fatalf("write .env.example: %v", err)
	}
	t.Setenv("TEST_PRESENT", "secret-val-do-not-print")
	t.Setenv("TEST_MISSING", "")

	var docOut bytes.Buffer
	docCmd := NewRootCmd()
	docCmd.SetOut(&docOut)
	docCmd.SetErr(&docOut)
	docCmd.SetArgs([]string{"doctor", "--dir", dir, "--check", "go", "--env", "--plain"})
	err := docCmd.Execute()
	if err == nil {
		t.Fatalf("expected doctor --env error when TEST_MISSING is unset\n%s", docOut.String())
	}
	// The failure must come from the env check, not from anything else (a
	// missing go binary would also produce an error here).
	if !strings.Contains(err.Error(), "environment variable") {
		t.Fatalf("expected the env-missing error, got: %v\n%s", err, docOut.String())
	}
	if !strings.Contains(docOut.String(), "TEST_MISSING") || !strings.Contains(docOut.String(), "[MISSING]") || strings.Contains(docOut.String(), "secret-val-do-not-print") {
		t.Errorf("unexpected doctor --env output:\n%s", docOut.String())
	}

	e2eFile := filepath.Join(dir, "e2e", "app.spec.ts")
	if err := os.MkdirAll(filepath.Dir(e2eFile), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(e2eFile, []byte("test('a', () => {});\n"), 0o644); err != nil {
		t.Fatalf("write e2e: %v", err)
	}
	var repOut bytes.Buffer
	repCmd := NewRootCmd()
	repCmd.SetOut(&repOut)
	repCmd.SetErr(&repOut)
	repCmd.SetArgs([]string{"report", "--dir", dir, "--pyramid", "--plain"})
	if err := repCmd.Execute(); err != nil {
		t.Fatalf("report --pyramid failed: %v\n%s", err, repOut.String())
	}
	if !strings.Contains(repOut.String(), "Test pyramid") || !strings.Contains(repOut.String(), "e2e") {
		t.Errorf("unexpected report --pyramid output:\n%s", repOut.String())
	}
}
