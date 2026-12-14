package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func TestCheckStageBadgeBothModes(t *testing.T) {
	cases := []struct {
		status string
		plain  bool
		want   string
	}{
		{"pass", true, "[PASS]"},
		{"fail", true, "[FAIL]"},
		{"skip", true, "[SKIP]"},
		{"pass", false, "✅ PASS"},
		{"fail", false, "❌ FAIL"},
		{"skip", false, "⏩ SKIP"},
		{"unknown", false, "⏩ SKIP"},
	}
	for _, c := range cases {
		if got := checkStageBadge(c.status, c.plain); got != c.want {
			t.Errorf("checkStageBadge(%q, plain=%t) = %q, want %q", c.status, c.plain, got, c.want)
		}
	}
}

func TestFormatGateCounts(t *testing.T) {
	if got := formatGateCounts(nil); got != "" {
		t.Errorf("formatGateCounts(nil) = %q, want an empty string", got)
	}
	got := formatGateCounts([]engine.GateCount{
		{Gate: "tests", Count: 3},
		{Gate: "lint", Count: 1},
	})
	if want := "tests (3x), lint (1x)"; got != want {
		t.Errorf("formatGateCounts = %q, want %q", got, want)
	}
}

func TestTruncateList(t *testing.T) {
	items := []string{"a", "b", "c", "d"}
	if got, want := truncateList(items, 4), "a, b, c, d"; got != want {
		t.Errorf("truncateList at the limit = %q, want %q", got, want)
	}
	if got, want := truncateList(items, 2), "a, b, ... (+2 more)"; got != want {
		t.Errorf("truncateList above the limit = %q, want %q", got, want)
	}
	if got := truncateList(nil, 3); got != "" {
		t.Errorf("truncateList(nil) = %q, want an empty string", got)
	}
}

func TestPrintVerboseRendersEverySection(t *testing.T) {
	files := make([]string, 0, 21)
	for i := 0; i < 21; i++ {
		files = append(files, "file"+string(rune('a'+i%26))+".md")
	}
	res := engine.ListVerboseResult{
		Presets: []engine.VerbosePresetInfo{
			{
				PresetInfo:  engine.PresetInfo{Name: "vitest", Description: "Vitest preset"},
				Files:       files,
				Skills:      []string{"qa-quality-gates"},
				Requires:    []string{"node"},
				MinVersions: map[string]string{"node": "23.6"},
			},
			{PresetInfo: engine.PresetInfo{Name: "ai-overlay", Description: "Skills only"}},
		},
		Modules: []engine.VerboseModuleInfo{
			{
				ModuleCatalogEntry: engine.ModuleCatalogEntry{Name: "bug-triage", Description: "Triage module", Presets: []string{"ai-overlay"}},
				Skills:             []string{"qa-bug-triage"},
				Agents:             []string{"qa-triage"},
				ManagedFiles:       []string{"a.md", "b.md", "c.md", "d.md", "e.md", "f.md"},
				UnmanagedFiles:     []string{"template.md"},
			},
			{ModuleCatalogEntry: engine.ModuleCatalogEntry{Name: "test-data", Description: "Test data module"}},
		},
		Adapters: []engine.AdapterInfo{{Name: "cursor", Description: "Cursor (AGENTS.md)"}},
	}

	var plain bytes.Buffer
	printVerbose(&plain, res, true)
	for _, want := range []string{
		"Presets (verbose):",
		"vitest - Vitest preset",
		"requires:  node >=23.6",
		"skills:    qa-quality-gates",
		"files (21):",
		"... and 1 more files",
		"ai-overlay - Skills only",
		"Modules (verbose, qakit add <module>):",
		"bug-triage - Triage module [ai-overlay]",
		"test-data - Test data module [all presets]",
		"agents:               qa-triage",
		"managed files (6):   a.md, b.md, c.md, d.md, e.md, ... (+1 more)",
		"unmanaged files (1): template.md",
		"Adapters (--adapters):",
		"cursor",
	} {
		if !strings.Contains(plain.String(), want) {
			t.Errorf("plain verbose output is missing %q:\n%s", want, plain.String())
		}
	}

	var decorated bytes.Buffer
	printVerbose(&decorated, res, false)
	if !strings.Contains(decorated.String(), "vitest — Vitest preset") {
		t.Errorf("decorated verbose output must use an em dash separator:\n%s", decorated.String())
	}
}

func TestRequiredToolsErrorMentionsOutdatedTools(t *testing.T) {
	missingOnly := requiredToolsError([]doctor.CheckResult{
		{Tool: doctor.ToolSpec{Name: "go"}, Found: true, VersionOK: true},
		{Tool: doctor.ToolSpec{Name: "node"}, Found: false},
	}, 1)
	if want := "1 required tool(s) missing"; missingOnly == nil || missingOnly.Error() != want {
		t.Errorf("requiredToolsError = %v, want %q", missingOnly, want)
	}

	outdated := requiredToolsError([]doctor.CheckResult{
		{Tool: doctor.ToolSpec{Name: "node"}, Found: true, VersionOK: false},
		{Tool: doctor.ToolSpec{Name: "cursor", Optional: true}, Found: true, VersionOK: false},
	}, 1)
	if want := "1 required tool(s) missing or outdated"; outdated == nil || outdated.Error() != want {
		t.Errorf("requiredToolsError with an outdated tool = %v, want %q", outdated, want)
	}

	// An outdated optional tool alone never switches the message.
	optionalOnly := requiredToolsError([]doctor.CheckResult{
		{Tool: doctor.ToolSpec{Name: "cursor", Optional: true}, Found: true, VersionOK: false},
	}, 0)
	if want := "0 required tool(s) missing"; optionalOnly == nil || optionalOnly.Error() != want {
		t.Errorf("requiredToolsError with an outdated optional tool = %v, want %q", optionalOnly, want)
	}
}

func TestDefaultIsInteractiveTTYNeedsTwoTerminals(t *testing.T) {
	var out bytes.Buffer
	if defaultIsInteractiveTTY(strings.NewReader(""), &out) {
		t.Error("buffers are never an interactive TTY")
	}
	if defaultIsInteractiveTTY(nil, nil) {
		t.Error("nil streams are never an interactive TTY")
	}
}
