package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rivo/uniseg"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/toolradar"
)

// allTableBadges returns every emoji badge rendered inside an aligned column,
// with the column width it must fit.
func allTableBadges() map[string]int {
	badges := map[string]int{}
	for _, a := range []engine.Action{
		engine.ActionCreate, engine.ActionOverwrite, engine.ActionUnchanged,
		engine.ActionSkipExists, engine.ActionSkipUnmanaged, engine.ActionUpdate,
		engine.ActionConflictSkip, engine.ActionRemove, engine.ActionUntrack,
	} {
		badges[actionBadge(a, false)] = actionColumnWidth
	}
	for _, s := range []engine.FileState{
		engine.StatusOK, engine.StatusModified, engine.StatusMissing,
		engine.StatusOutdated, engine.StatusOrphaned,
	} {
		badges[statusBadge(s, false)] = statusColumnWidth
	}
	for _, s := range []engine.AuditStatus{
		engine.AuditStatusUnwaived, engine.AuditStatusInvalidWaiver, engine.AuditStatusExpiredWaiver,
	} {
		badges[auditStatusBadge(s, false)] = auditColumnWidth
	}
	for _, d := range [][2]bool{{true, false}, {false, true}, {false, false}} {
		badges[doctorBadge(d[0], d[1], false)] = doctorColumnWidth
	}
	for _, g := range []string{gateBadgeRunning, gateBadgePassed, gateBadgeFailed} {
		badges[progressBadge(g, false)] = gateColumnWidth
	}
	for _, s := range []toolradar.Severity{
		toolradar.SeverityMajor, toolradar.SeverityMinor, toolradar.SeverityPatch,
		toolradar.SeverityUpToDate, toolradar.SeverityUnpinned, toolradar.SeverityError,
	} {
		badges[radarSeverityBadge(s, false)] = radarColumnWidth
	}
	return badges
}

// Emoji that need U+FE0F render one or two columns depending on the terminal,
// so they can never be aligned reliably; table badges must avoid them and
// must fit their column.
func TestTableBadgesAvoidVariationSelectorsAndFitColumns(t *testing.T) {
	for badge, width := range allTableBadges() {
		if strings.ContainsRune(badge, '\uFE0F') {
			t.Errorf("badge %q contains U+FE0F; use a single-code-point wide emoji", badge)
		}
		if strings.Contains(badge, "  ") {
			t.Errorf("badge %q contains manual double-space padding", badge)
		}
		if w := uniseg.StringWidth(badge); w > width {
			t.Errorf("badge %q is %d columns wide, exceeds column width %d", badge, w, width)
		}
	}
}

func TestPadRightUsesDisplayWidth(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{in: "ok", width: 5, want: "ok   "},
		{in: "✅ ok", width: 7, want: "✅ ok  "}, // ✅ is two columns
		{in: "too-long", width: 3, want: "too-long"},
		{in: "", width: 2, want: "  "},
	}
	for _, tt := range tests {
		if got := padRight(tt.in, tt.width); got != tt.want {
			t.Errorf("padRight(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
	}
}

// assertColumnAligned fails unless marker starts at the same display column in
// every line of out that contains it.
func assertColumnAligned(t *testing.T, label, out, marker string, wantLines int) {
	t.Helper()
	col, seen := -1, 0
	for _, line := range strings.Split(out, "\n") {
		idx := strings.Index(line, marker)
		if idx < 0 {
			continue
		}
		seen++
		got := uniseg.StringWidth(line[:idx])
		if col == -1 {
			col = got
		} else if got != col {
			t.Errorf("%s: %q starts at column %d, want %d in line %q", label, marker, got, col, line)
		}
	}
	if seen != wantLines {
		t.Fatalf("%s: found %d lines with %q, want %d:\n%s", label, seen, marker, wantLines, out)
	}
}

// The path column must start at the same display column for every status.
func TestStatusTablePathColumnAligned(t *testing.T) {
	states := []engine.FileState{
		engine.StatusOK, engine.StatusModified, engine.StatusMissing,
		engine.StatusOutdated, engine.StatusOrphaned,
	}
	var files []engine.StatusFile
	for _, s := range states {
		files = append(files, engine.StatusFile{Path: "PATH-" + string(s), State: s, Managed: true})
	}
	for _, plain := range []bool{false, true} {
		var buf bytes.Buffer
		printStatusFiles(&buf, files, plain)
		assertColumnAligned(t, "status plain="+strconv.FormatBool(plain), buf.String(), "PATH-", len(states))
	}
}

// The path column must start at the same display column for every action
// (init, add, sync, remove tables).
func TestActionTablePathColumnAligned(t *testing.T) {
	actions := []engine.Action{
		engine.ActionCreate, engine.ActionOverwrite, engine.ActionUnchanged,
		engine.ActionSkipExists, engine.ActionSkipUnmanaged, engine.ActionUpdate,
		engine.ActionConflictSkip, engine.ActionRemove, engine.ActionUntrack,
	}
	var files []engine.FileResult
	for _, a := range actions {
		files = append(files, engine.FileResult{Path: "PATH-" + string(a), Action: a, Managed: true})
	}
	for _, plain := range []bool{false, true} {
		var buf bytes.Buffer
		printFileResults(&buf, files, plain)
		assertColumnAligned(t, "action plain="+strconv.FormatBool(plain), buf.String(), "PATH-", len(actions))
	}
}

// Tool names and install/upgrade hints line up for every doctor badge.
func TestDoctorTableColumnsAligned(t *testing.T) {
	results := []doctor.CheckResult{
		{Tool: doctor.ToolSpec{Name: "TOOL-ok", Category: "runtime"}, Found: true, VersionOK: true, ResolvedPath: "/bin/ok"},
		{Tool: doctor.ToolSpec{Name: "TOOL-opt", Category: "runtime", Optional: true}, InstallHint: "get opt"},
		{Tool: doctor.ToolSpec{Name: "TOOL-miss", Category: "runtime"}, InstallHint: "get miss"},
		{Tool: doctor.ToolSpec{Name: "TOOL-old", Category: "runtime"}, Found: true, ResolvedPath: "/bin/old", InstallHint: "upgrade old"},
	}
	for _, plain := range []bool{false, true} {
		var buf bytes.Buffer
		writeDoctorReport(&buf, results, plain)
		label := "doctor plain=" + strconv.FormatBool(plain)
		assertColumnAligned(t, label, buf.String(), "TOOL-", len(results))

		// Hints start where the tool name starts.
		toolCol, hintCol := -1, -1
		for _, line := range strings.Split(buf.String(), "\n") {
			if i := strings.Index(line, "TOOL-"); i >= 0 && toolCol == -1 {
				toolCol = uniseg.StringWidth(line[:i])
			}
			if i := strings.Index(line, "install:"); i >= 0 && hintCol == -1 {
				hintCol = uniseg.StringWidth(line[:i])
			}
		}
		if toolCol != hintCol {
			t.Errorf("%s: hints start at column %d, tool names at %d:\n%s", label, hintCol, toolCol, buf.String())
		}
		assertColumnAligned(t, label+" hints", strings.ReplaceAll(buf.String(), "upgrade:", "install:"), "install:", 3)
	}
}

// The rule and path columns of audit findings line up for every audit status.
func TestAuditFindingsColumnsAligned(t *testing.T) {
	dir := t.TempDir()
	content := `test.skip("unwaived", () => {});
// qakit-waiver: owner=@alice expires=2020-01-01 reason="expired"
it.fixme("expired", () => {});
// qakit-waiver: owner=@alice
test.only("invalid", () => {});
`
	if err := os.WriteFile(filepath.Join(dir, "f.spec.ts"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, plain := range []bool{false, true} {
		args := []string{"audit", "--dir", dir}
		if plain {
			args = append(args, "--plain")
		}
		t.Setenv("NO_COLOR", "")
		var out bytes.Buffer
		cmd := NewRootCmd()
		cmd.SetArgs(args)
		cmd.SetOut(&out)
		cmd.SetErr(io.Discard)
		_ = cmd.Execute() // findings exit non-zero by design

		label := "audit plain=" + strconv.FormatBool(plain)
		for _, want := range []string{"unwaived", "expired-waiver", "invalid-waiver"} {
			if !strings.Contains(strings.ToLower(out.String()), want) {
				t.Fatalf("%s: output lacks %s finding:\n%s", label, want, out.String())
			}
		}
		assertColumnAligned(t, label, out.String(), "f.spec.ts:", 3)
	}
}
