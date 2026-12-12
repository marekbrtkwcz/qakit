package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func TestDoctorBadge(t *testing.T) {
	cases := []struct {
		found, optional, plain bool
		want                   string
	}{
		{found: true, plain: true, want: "[OK]"},
		{found: true, plain: false, want: "✅ OK"},
		{optional: true, plain: true, want: "[OPTIONAL]"},
		{optional: true, plain: false, want: "🟡 OPTIONAL"},
		{plain: true, want: "[MISSING]"},
		{plain: false, want: "❌ MISSING"},
	}
	for _, tc := range cases {
		got := doctorBadge(tc.found, tc.optional, tc.plain)
		if got != tc.want {
			t.Errorf("doctorBadge(%v,%v,%v) = %q, want %q", tc.found, tc.optional, tc.plain, got, tc.want)
		}
	}
}

func TestActionBadge(t *testing.T) {
	actions := []engine.Action{
		engine.ActionCreate,
		engine.ActionUpdate,
		engine.ActionOverwrite,
		engine.ActionUnchanged,
		engine.ActionSkipExists,
		engine.ActionSkipUnmanaged,
		engine.ActionConflictSkip,
		engine.ActionRemove,
		engine.ActionUntrack,
	}
	// Plain mode: always the raw action string.
	for _, a := range actions {
		got := actionBadge(a, true)
		if got != string(a) {
			t.Errorf("actionBadge(%q, plain=true) = %q, want %q", a, got, string(a))
		}
	}
	// Non-plain mode: emoji variants for known actions.
	nonPlain := map[engine.Action]string{
		engine.ActionCreate:        "✨ create",
		engine.ActionUpdate:        "🔄 update",
		engine.ActionOverwrite:     "🔁 overwrite",
		engine.ActionUnchanged:     "✅ unchanged",
		engine.ActionSkipExists:    "⏩ skip-exists",
		engine.ActionSkipUnmanaged: "🔒 skip-unmanaged",
		engine.ActionConflictSkip:  "🟡 conflict-skip",
		engine.ActionRemove:        "🚮 remove",
		engine.ActionUntrack:       "📤 untrack",
	}
	for a, want := range nonPlain {
		got := actionBadge(a, false)
		if got != want {
			t.Errorf("actionBadge(%q, plain=false) = %q, want %q", a, got, want)
		}
	}
	// Unknown action falls back to raw string even in non-plain mode.
	unknown := engine.Action("unknown-action")
	if got := actionBadge(unknown, false); got != "unknown-action" {
		t.Errorf("actionBadge(unknown, plain=false) = %q, want %q", got, "unknown-action")
	}
}

func TestStatusBadge(t *testing.T) {
	states := []engine.FileState{
		engine.StatusOK,
		engine.StatusModified,
		engine.StatusOutdated,
		engine.StatusMissing,
		engine.StatusOrphaned,
	}
	// Plain mode: raw state string.
	for _, s := range states {
		got := statusBadge(s, true)
		if got != string(s) {
			t.Errorf("statusBadge(%q, plain=true) = %q, want %q", s, got, string(s))
		}
	}
	// Non-plain mode: emoji variants.
	nonPlain := map[engine.FileState]string{
		engine.StatusOK:       "✅ ok",
		engine.StatusModified: "🟡 modified",
		engine.StatusOutdated: "🔄 outdated",
		engine.StatusMissing:  "❌ missing",
		engine.StatusOrphaned: "👻 orphaned",
	}
	for s, want := range nonPlain {
		got := statusBadge(s, false)
		if got != want {
			t.Errorf("statusBadge(%q, plain=false) = %q, want %q", s, got, want)
		}
	}
	// Unknown state falls back to raw string.
	unknown := engine.FileState("weird")
	if got := statusBadge(unknown, false); got != "weird" {
		t.Errorf("statusBadge(unknown, plain=false) = %q, want %q", got, "weird")
	}
}

func TestAuditStatusBadge(t *testing.T) {
	// Plain mode: uppercase status.
	if got := auditStatusBadge(engine.AuditStatusExpiredWaiver, true); got != "EXPIRED-WAIVER" {
		t.Errorf("auditStatusBadge(expired, plain) = %q, want %q", got, "EXPIRED-WAIVER")
	}
	if got := auditStatusBadge(engine.AuditStatusInvalidWaiver, true); got != "INVALID-WAIVER" {
		t.Errorf("auditStatusBadge(invalid, plain) = %q, want %q", got, "INVALID-WAIVER")
	}
	if got := auditStatusBadge(engine.AuditStatusUnwaived, true); got != "UNWAIVED" {
		t.Errorf("auditStatusBadge(unwaived, plain) = %q, want %q", got, "UNWAIVED")
	}
	// Non-plain mode: emoji variants.
	if got := auditStatusBadge(engine.AuditStatusExpiredWaiver, false); got != "⏰ expired-waiver" {
		t.Errorf("auditStatusBadge(expired, color) = %q, want %q", got, "⏰ expired-waiver")
	}
	if got := auditStatusBadge(engine.AuditStatusInvalidWaiver, false); got != "🚫 invalid-waiver" {
		t.Errorf("auditStatusBadge(invalid, color) = %q, want %q", got, "🚫 invalid-waiver")
	}
	if got := auditStatusBadge(engine.AuditStatusUnwaived, false); got != "❌ unwaived" {
		t.Errorf("auditStatusBadge(unwaived, color) = %q, want %q", got, "❌ unwaived")
	}
}

func TestShortSHA(t *testing.T) {
	cases := map[string]string{
		"":              "none",
		"abc":           "abc",
		"abcdefghijkl":  "abcdefghijkl",
		"abcdefghijklm": "abcdefghijkl",
		"abcdef1234567890abcdef1234567890abcdef12": "abcdef123456",
	}
	for in, want := range cases {
		got := shortSHA(in)
		if got != want {
			t.Errorf("shortSHA(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProgressBadge(t *testing.T) {
	// Plain mode: raw badge.
	if got := progressBadge(gateBadgeRunning, true); got != gateBadgeRunning {
		t.Errorf("progressBadge(running, plain) = %q, want %q", got, gateBadgeRunning)
	}
	if got := progressBadge(gateBadgeFailed, true); got != gateBadgeFailed {
		t.Errorf("progressBadge(failed, plain) = %q, want %q", got, gateBadgeFailed)
	}
	if got := progressBadge(gateBadgePassed, true); got != gateBadgePassed {
		t.Errorf("progressBadge(passed, plain) = %q, want %q", got, gateBadgePassed)
	}
	// Non-plain mode.
	if got := progressBadge(gateBadgeRunning, false); got != "▸" {
		t.Errorf("progressBadge(running, color) = %q, want %q", got, "▸")
	}
	if got := progressBadge(gateBadgeFailed, false); got != "❌ FAIL" {
		t.Errorf("progressBadge(failed, color) = %q, want %q", got, "❌ FAIL")
	}
	if got := progressBadge(gateBadgePassed, false); got != "✅ pass" {
		t.Errorf("progressBadge(passed, color) = %q, want %q", got, "✅ pass")
	}
}

func TestProgressGutter(t *testing.T) {
	if got := progressGutter(true); got != "   |" {
		t.Errorf("progressGutter(plain) = %q, want %q", got, "   |")
	}
	if got := progressGutter(false); got != "   │" {
		t.Errorf("progressGutter(color) = %q, want %q", got, "   │")
	}
}

func TestHeaderPrefix(t *testing.T) {
	if got := headerPrefix("🔒", true); got != "" {
		t.Errorf("headerPrefix(plain) = %q, want empty", got)
	}
	if got := headerPrefix("🔒", false); got != "🔒 " {
		t.Errorf("headerPrefix(color) = %q, want %q", got, "🔒 ")
	}
}

func TestManagedTag(t *testing.T) {
	if got := managedTag(true); got != "managed" {
		t.Errorf("managedTag(true) = %q, want %q", got, "managed")
	}
	if got := managedTag(false); got != "local-overlay" {
		t.Errorf("managedTag(false) = %q, want %q", got, "local-overlay")
	}
}

func TestIsPlainMode(t *testing.T) {
	var buf bytes.Buffer
	t.Setenv("NO_COLOR", "")

	// In-memory writers keep emoji unless asked otherwise.
	if isPlainMode(false, &buf) {
		t.Error("isPlainMode(false, buffer) = true, want false")
	}
	// Explicit plain flag wins.
	if !isPlainMode(true, &buf) {
		t.Error("isPlainMode(true, buffer) = false, want true")
	}

	// A file that is not a terminal (redirect, pipe, CI log) is plain.
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if !isPlainMode(false, f) {
		t.Error("isPlainMode(false, regular file) = false, want true")
	}

	// A terminal keeps emoji.
	orig := isTerminal
	isTerminal = func(*os.File) bool { return true }
	t.Cleanup(func() { isTerminal = orig })
	if isPlainMode(false, f) {
		t.Error("isPlainMode(false, tty) = true, want false")
	}

	// NO_COLOR env var enables plain mode even on a terminal.
	t.Setenv("NO_COLOR", "1")
	if !isPlainMode(false, f) {
		t.Error("isPlainMode(false, tty) with NO_COLOR=1 = false, want true")
	}
}

func TestWriteReportFile(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/sub/report.txt"
	content := "hello report"
	err := writeReportFile(path, func(w io.Writer) error {
		_, e := w.Write([]byte(content))
		return e
	})
	if err != nil {
		t.Fatalf("writeReportFile: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if string(data) != content {
		t.Fatalf("report content = %q, want %q", string(data), content)
	}

	// Render error must not leave a file behind.
	badPath := dir + "/bad.txt"
	renderErr := errors.New("render failed")
	err = writeReportFile(badPath, func(w io.Writer) error {
		return renderErr
	})
	if !errors.Is(err, renderErr) {
		t.Fatalf("expected render error, got %v", err)
	}
	if _, statErr := os.Stat(badPath); !os.IsNotExist(statErr) {
		t.Fatalf("failed render left a file behind: %s", badPath)
	}
}
