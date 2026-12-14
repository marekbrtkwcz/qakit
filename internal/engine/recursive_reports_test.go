package engine

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine/audit"
)

func TestWriteRecursiveSARIFAndJUnit(t *testing.T) {
	root := t.TempDir()
	wsAPI := filepath.Join(root, "services", "api")

	auditRes := RecursiveAuditResult{
		Root: root,
		Workspaces: []WorkspaceAudit{
			{
				Dir: root,
				Audit: AuditResult{
					Dir:      root,
					Passed:   true,
					Findings: []AuditFinding{{Path: "root_test.go", Line: 10, Rule: audit.RuleSkipTest, Status: audit.StatusUnwaived, Snippet: "t.Skip()"}},
				},
			},
			{
				Dir: wsAPI,
				Audit: AuditResult{
					Dir:      wsAPI,
					Passed:   false,
					Unwaived: 1,
					Findings: []AuditFinding{{Path: "tests/app.spec.ts", Line: 5, Rule: audit.RuleHardSleep, Status: audit.StatusUnwaived, Snippet: "page.waitForTimeout(1000)"}},
				},
			},
		},
	}

	var auditBuf bytes.Buffer
	if err := WriteAuditRecursiveSARIF(&auditBuf, auditRes, "1.7.0"); err != nil {
		t.Fatalf("WriteAuditRecursiveSARIF: %v", err)
	}
	if !strings.Contains(auditBuf.String(), "services/api/tests/app.spec.ts") || !strings.Contains(auditBuf.String(), "root_test.go") {
		t.Errorf("recursive audit SARIF missing expected normalized paths:\n%s", auditBuf.String())
	}

	verifyRes := RecursiveVerifyResult{
		Root: root,
		Workspaces: []WorkspaceVerify{
			{
				Dir: wsAPI,
				Verify: VerifyResult{
					Dir:    wsAPI,
					Passed: false,
					Failed: 1,
					Gates: []GateRun{
						{Gate: "unit", Round: 1, ExitCode: 0, DurationMs: 120},
						{Gate: "e2e", Round: 1, ExitCode: 1, DurationMs: 450, Output: "boom"},
					},
				},
			},
			{
				Dir: filepath.Join(root, "services", "broken"),
				Err: "load manifest: missing",
			},
		},
	}

	var junitBuf bytes.Buffer
	if err := WriteVerifyRecursiveJUnit(&junitBuf, verifyRes); err != nil {
		t.Fatalf("WriteVerifyRecursiveJUnit: %v", err)
	}
	junitXML := junitBuf.String()
	for _, want := range []string{`<testsuite name="services/api"`, `classname="qakit.verify.services/api.e2e"`, `type="workspace-error"`} {
		if !strings.Contains(junitXML, want) {
			t.Errorf("recursive JUnit missing %q:\n%s", want, junitXML)
		}
	}

	var verifySARIF bytes.Buffer
	if err := WriteVerifyRecursiveSARIF(&verifySARIF, verifyRes, "1.7.0"); err != nil {
		t.Fatalf("WriteVerifyRecursiveSARIF: %v", err)
	}
	if !strings.Contains(verifySARIF.String(), "services/api/e2e") {
		t.Errorf("recursive verify SARIF missing prefixed gate:\n%s", verifySARIF.String())
	}

	checkRes := RecursiveCheckResult{
		Root: root,
		Workspaces: []WorkspaceCheck{
			{
				Dir: wsAPI,
				Check: CheckResult{
					Audit:  &auditRes.Workspaces[1].Audit,
					Verify: &verifyRes.Workspaces[0].Verify,
				},
			},
		},
	}
	var checkSARIF bytes.Buffer
	if err := WriteCheckRecursiveSARIF(&checkSARIF, checkRes, "1.7.0"); err != nil {
		t.Fatalf("WriteCheckRecursiveSARIF: %v", err)
	}
	var parsed struct {
		Runs []json.RawMessage `json:"runs"`
	}
	if err := json.Unmarshal(checkSARIF.Bytes(), &parsed); err != nil {
		t.Fatalf("parse combined SARIF: %v", err)
	}
	if len(parsed.Runs) != 2 {
		t.Errorf("expected 2 SARIF runs (audit + verify), got %d", len(parsed.Runs))
	}

	var checkJUnit bytes.Buffer
	if err := WriteCheckRecursiveJUnit(&checkJUnit, checkRes); err != nil {
		t.Fatalf("WriteCheckRecursiveJUnit: %v", err)
	}
	if !strings.Contains(checkJUnit.String(), `services/api`) {
		t.Errorf("recursive check JUnit missing workspace:\n%s", checkJUnit.String())
	}
}
