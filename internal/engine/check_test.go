package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckUnifiedWorkflowSARIFAndMarkdown(t *testing.T) {
	dir := t.TempDir()
	if _, err := Init(InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	// Clean check (skip doctor/verify so the test is hermetic and fast).
	res, err := Check(CheckOptions{Dir: dir, SkipDoctor: true, SkipVerify: true})
	if err != nil {
		t.Fatalf("Check clean: %v", err)
	}
	if !res.Passed || res.ExitCode != 0 {
		t.Fatalf("expected clean Check, got %+v", res)
	}

	// Introduce an unwaived skip -> check fails with exit code 2.
	if err := os.MkdirAll(filepath.Join(dir, "tests"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tests", "bad.test.ts"), []byte("test.skip('broken', () => {});\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	failRes, err := Check(CheckOptions{Dir: dir, SkipDoctor: true, SkipVerify: true})
	if err != nil {
		t.Fatalf("Check fail: %v", err)
	}
	if failRes.Passed || failRes.ExitCode != 2 {
		t.Fatalf("expected failed Check with exit code 2, got %+v", failRes)
	}

	// Combined SARIF is valid SARIF 2.1.0 containing the audit run.
	var sarifBuf bytes.Buffer
	if err := WriteCheckSARIF(&sarifBuf, failRes, "1.3.0"); err != nil {
		t.Fatalf("WriteCheckSARIF: %v", err)
	}
	var sarifDoc struct {
		Version string            `json:"version"`
		Runs    []json.RawMessage `json:"runs"`
	}
	if err := json.Unmarshal(sarifBuf.Bytes(), &sarifDoc); err != nil {
		t.Fatalf("unmarshal check SARIF: %v", err)
	}
	if sarifDoc.Version != "2.1.0" || len(sarifDoc.Runs) != 1 {
		t.Fatalf("unexpected check SARIF: version=%q runs=%d", sarifDoc.Version, len(sarifDoc.Runs))
	}

	// Markdown summary renders table + audit finding.
	var mdBuf bytes.Buffer
	if err := WriteCheckMarkdown(&mdBuf, failRes); err != nil {
		t.Fatalf("WriteCheckMarkdown: %v", err)
	}
	md := mdBuf.String()
	for _, want := range []string{"## qakit check — FAIL (exit 2)", "| `status` | **PASS** |", "| `audit` | **FAIL** |", "tests/bad.test.ts:1"} {
		if !strings.Contains(md, want) {
			t.Fatalf("Markdown summary missing %q:\n%s", want, md)
		}
	}
}
