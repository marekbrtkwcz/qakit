package audit

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAuditExpiringWithinWarnsWithoutFailing(t *testing.T) {
	dir := t.TempDir()
	src := `package demo

import "testing"

func TestDemo(t *testing.T) {
	// qakit-waiver: owner=@alice expires=2026-06-20 reason="short term"
	t.Skip("soon")
	// qakit-waiver: owner=@bob expires=2026-08-01 reason="later"
	t.Skip("later")
}
`
	if err := os.WriteFile(filepath.Join(dir, "demo_test.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	res, err := Run(Options{
		Dir:                dir,
		Now:                time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC),
		ExpiringWithinDays: 14,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.Passed {
		t.Fatalf("expected non-blocking pass, got %+v", res)
	}
	if res.Waived != 2 || res.ExpiringSoon != 1 || len(res.ExpiringWaivers) != 1 {
		t.Fatalf("expected 2 waived / 1 expiring soon, got %+v", res)
	}
	if res.ExpiringWaivers[0].Waiver.Owner != "@alice" {
		t.Fatalf("expected @alice expiring waiver, got %+v", res.ExpiringWaivers[0])
	}

	var buf bytes.Buffer
	if err := WriteSARIF(&buf, res, "1.3.0"); err != nil {
		t.Fatalf("WriteSARIF: %v", err)
	}
	var log sarifLog
	if err := json.Unmarshal(buf.Bytes(), &log); err != nil {
		t.Fatalf("unmarshal sarif: %v", err)
	}
	foundWarning := false
	for _, r := range log.Runs[0].Results {
		if r.Level == "warning" && r.Properties["status"] == "expiring-waiver" {
			foundWarning = true
		}
	}
	if !foundWarning {
		t.Fatalf("expected SARIF warning for expiring waiver:\n%s", buf.String())
	}
}
