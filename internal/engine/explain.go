package engine

import (
	"fmt"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/doctor"
)

// ExplainKind classifies what a name passed to `qakit explain <name>` refers to.
type ExplainKind string

const (
	ExplainKindAuditRule ExplainKind = "audit-rule"
	ExplainKindPreset    ExplainKind = "preset"
	ExplainKindModule    ExplainKind = "module"
	ExplainKindGuide     ExplainKind = "guide"
)

// GuideInfo holds an embedded offline topic guide returned by `qakit explain <topic>`.
type GuideInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
}

// ExplainResult is the unified explanation returned by Explain: exactly one of
// AuditRule, Preset, Module, or Guide is set, matching Kind.
type ExplainResult struct {
	Kind      ExplainKind           `json:"kind"`
	Name      string                `json:"name"`
	AuditRule *AuditRuleExplanation `json:"auditRule,omitempty"`
	Preset    *VerbosePresetInfo    `json:"preset,omitempty"`
	Module    *VerboseModuleInfo    `json:"module,omitempty"`
	Guide     *GuideInfo            `json:"guide,omitempty"`
}

// Explain resolves name as an audit rule, an embedded preset, or an attachable
// module (in that order) and returns its explanation. An unknown name is a hard
// error listing the available presets and modules.
func Explain(name string) (ExplainResult, error) {
	if exp, err := ExplainAuditRule(name); err == nil {
		return ExplainResult{Kind: ExplainKindAuditRule, Name: string(exp.Rule), AuditRule: &exp}, nil
	}
	for _, p := range assets.AvailablePresets() {
		if p != name {
			continue
		}
		vp := VerbosePresetInfo{PresetInfo: PresetInfo{Name: p, Description: presetDescription(p)}}
		vp.Files = presetFiles(p)
		vp.Skills = presetSkills(p)
		vp.Requires, vp.MinVersions = doctor.RequiredToolsForPreset(p)
		return ExplainResult{Kind: ExplainKindPreset, Name: p, Preset: &vp}, nil
	}
	for _, m := range assets.AvailableModules() {
		if m != name {
			continue
		}
		info, err := assets.LoadModuleInfo(m)
		if err != nil {
			return ExplainResult{}, err
		}
		vm := VerboseModuleInfo{ModuleCatalogEntry: ModuleCatalogEntry{
			Name:        info.Name,
			Description: info.Description,
			Presets:     info.Presets,
		}}
		classifyModuleContent(&vm)
		return ExplainResult{Kind: ExplainKindModule, Name: m, Module: &vm}, nil
	}
	if g, ok := lookupGuide(name); ok {
		return ExplainResult{Kind: ExplainKindGuide, Name: g.Name, Guide: &g}, nil
	}
	return ExplainResult{}, fmt.Errorf("unknown name %q: not an audit rule, preset, module, or guide (presets: %s; modules: %s; guides: %s)",
		name, strings.Join(assets.AvailablePresets(), ", "), strings.Join(assets.AvailableModules(), ", "), strings.Join(AvailableGuides(), ", "))
}

var offlineGuides = []GuideInfo{
	{
		Name:    "workflow",
		Title:   "QA Engineering Workflow (4-Stage vs Fast-Track)",
		Summary: "How qa-planner, qa-writer, qa-refactor, and qa-review fit together",
		Body: `1. Choose scope:
   - Full 4-stage pipeline (new features, multi-file suites, risky flows):
     invoke 'qa-pipeline' (qa-planner -> qa-writer -> qa-refactor -> qa-review)
   - Fast-Track (small regression or 1-file fix):
     qa-writer -> qakit audit & qakit verify (green twice)

2. Proof & Quality Gates:
   - Save test plans in docs/test-plans/<feature>.md with scenario IDs (CP-*, NB-*, SD-*).
   - Run 'qakit audit --plain' (no unwaived skips, no secret leaks, no weakening).
   - Run 'qakit verify --plain' (every gate must pass twice in a row).
   - Enforce Approval Gate in qa-review before applying review edits.`,
	},
	{
		Name:    "proof-standards",
		Title:   "Proof Standards for Trustworthy Tests",
		Summary: "What makes a test a real proof rather than coverage theater",
		Body: `1. Exercise the real user path — avoid test-only endpoints or internal state setters.
2. Assert observable outcomes AND side effects (written files, DB rows, emitted events/emails), not only HTTP 200 or element visibility.
3. For dry-run or safe modes, verify what was actually skipped on disk/network rather than trusting flag names.
4. Keep assertions deterministic; never hide flakiness behind retries or arbitrary sleeps.
5. When a reviewer catches the same mistake twice, encode it in types/lint/audit rules or a skill.`,
	},
	{
		Name:    "flaky",
		Title:   "Flaky Test Triage & Quarantine",
		Summary: "Reproducing nondeterminism, time-bounded quarantine, and JUnit/HTML trends",
		Body: `1. Reproduce: run 'qakit verify --plain' (green twice) or delegate to qa-flaky-hunter.
2. Diagnose per-case flakes: 'qakit report --junit test-results.xml --html report.html'.
3. Time-bounded quarantine (never a permanent skip):
   qakit quarantine add <gate> --until YYYY-MM-DD --owner @you --reason "issue #123"
4. Fix root cause, release quarantine ('qakit quarantine remove <gate>'), and verify green twice.`,
	},
	{
		Name:    "mcp",
		Title:   "MCP Integration (qakit mcp + Live Browser MCP)",
		Summary: "Connecting AI coding agents to qakit gates and live browser sessions",
		Body: `1. Install the mcp-config module: 'qakit add mcp-config'.
2. 'qakit mcp' exposes read-only/gated tools (status, doctor, audit, verify, trace, explain) over stdio.
   Note: MCP verify requires verify.gates in .qakit.json to match HEAD (anti-tampering guard).
3. Pair with Playwright MCP (@playwright/mcp) or 'npx e2e mcp' so agents can inspect the live UI while drafting deterministic tests.`,
	},
	{
		Name:    "ci",
		Title:   "CI/CD Quality Gates & Reporting",
		Summary: "Running qakit check, --since, SARIF, ratchet, and HTML reports in CI",
		Body: `1. Single CI entrypoint:
   qakit check --plain --record --sarif qakit.sarif --summary qakit-summary.md
2. Fast PR checks: add '--since origin/main' to scope audit & workspace verify to changed files.
3. Ratchet protection: 'qakit audit --ratchet' fails if coverage thresholds drop or baseline debt grows.
4. Self-contained CI artifact: 'qakit report --html qakit-report.html' (single file, zero CDN).`,
	},
	{
		Name:    "radar",
		Title:   "Tool Radar (On-Demand Tooling Updates)",
		Summary: "Scanning QA dependencies and runtimes for upstream releases",
		Body: `1. In a user project: 'qakit radar --outdated-only --notes'
   Scans package.json, pyproject.toml, and runtimes matching .qakit.json.
2. In the qakit repository: 'qakit radar --presets --outdated-only --notes --markdown'
3. Filter by preset, tool, or ecosystem: 'qakit radar --only web-e2e,k6,python'
4. Offline commands (status, doctor, audit, verify, upgrade) never make network calls; only explicit 'qakit radar' queries upstream registries.`,
	},
}

// AvailableGuides returns the names of all built-in offline topic guides.
func AvailableGuides() []string {
	out := make([]string, len(offlineGuides))
	for i, g := range offlineGuides {
		out[i] = g.Name
	}
	return out
}

// ExplainAllGuides returns all built-in offline topic guides.
func ExplainAllGuides() []GuideInfo {
	out := make([]GuideInfo, len(offlineGuides))
	copy(out, offlineGuides)
	return out
}

func lookupGuide(name string) (GuideInfo, bool) {
	norm := strings.ToLower(strings.TrimSpace(name))
	for _, g := range offlineGuides {
		if g.Name == norm {
			return g, true
		}
	}
	return GuideInfo{}, false
}
