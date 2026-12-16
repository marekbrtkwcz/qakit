package mcp

import (
	"fmt"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/doctor"
)

func boolPtr(v bool) *bool { return &v }

func readOnlyAnnotations() *ToolAnnotations {
	return &ToolAnnotations{
		ReadOnlyHint:    boolPtr(true),
		DestructiveHint: boolPtr(false),
		IdempotentHint:  boolPtr(true),
		OpenWorldHint:   boolPtr(false),
	}
}

func mutatingAnnotations(idempotent bool) *ToolAnnotations {
	return &ToolAnnotations{
		ReadOnlyHint:    boolPtr(false),
		DestructiveHint: boolPtr(true),
		IdempotentHint:  boolPtr(idempotent),
		OpenWorldHint:   boolPtr(false),
	}
}

func (s *Server) listTools() []Tool {
	presets := assets.AvailablePresets()
	modules := assets.AvailableModules()
	adapters := adapter.Available()
	tools := doctor.ToolNames()

	return []Tool{
		{
			Name:        "qakit_doctor",
			Description: "Check local runtimes and AI CLI binaries (auto-detects preset requirements from .qakit.json when dir is provided). Read-only; never modifies the system or repository.",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Optional repository directory to read .qakit.json preset/module requirements.",
					},
					"tools": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "enum": tools},
						"description": fmt.Sprintf("Optional list of tool names to check (%s).", strings.Join(tools, ", ")),
					},
				},
			},
		},
		{
			Name:        "qakit_doctor_fix",
			Description: "Repair common repository configuration issues: set git core.hooksPath=.githooks when the git-hooks module is attached, and add missing AGENTS.md references to CLAUDE.md, GEMINI.md, and .github/copilot-instructions.md. Modifies repository-local files and git config.",
			Annotations: mutatingAnnotations(true),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Repository directory to repair (defaults to '.').",
					},
				},
			},
		},
		{
			Name:        "qakit_list",
			Description: "List available qakit presets, attachable modules (with compatibility), and AI client adapters. With verbose=true, includes files, skills, and runtime requirements for each preset/module.",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"verbose": map[string]any{
						"type":        "boolean",
						"description": "Include per-preset/per-module file lists, skills, and runtime requirements (default false).",
					},
				},
			},
		},
		{
			Name:        "qakit_status",
			Description: "Report drift against .qakit.json without modifying files (ok, modified, outdated, missing, orphaned).",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
				},
			},
		},
		{
			Name:        "qakit_diff",
			Description: "Show unified diffs for drifted managed files without modifying disk.",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
				},
			},
		},
		{
			Name:        "qakit_report",
			Description: "Summarize the local run history from .qakit/history.jsonl (offline, opt-in): pass rate, most frequent flaky/failed/quarantined gates, gate duration drift, waiver count trends, optional per-test-case JUnit XML flakiness/slowness diagnostics, and optional static test-pyramid distribution (unit / api / e2e / perf). Read-only; never records or leaves the repository. Returns exists=false when the repository never opted into recording.",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir":        map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"last":       map[string]any{"type": "integer", "minimum": 1, "maximum": 500, "description": "Number of most recent runs to aggregate (default: 20)."},
					"compare":    map[string]any{"type": "integer", "minimum": 1, "description": "Compare the latest N runs with the N runs before them: pass-rate delta, new flaky gates, new failures (release review)."},
					"junitPaths": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional JUnit XML files or directories to analyze for per-test-case flakiness and slowest cases."},
					"pyramid":    map[string]any{"type": "boolean", "description": "Include the static test-pyramid distribution (unit / api / e2e / perf) and inverted-pyramid warning (default: false)."},
				},
			},
		},
		{
			Name:        "qakit_trace",
			Description: "Verify traceability between markdown test plans (CP-*, NB-*, SD-* under docs/test-plans, excluding TEMPLATE.md) and test code. Read-only; reports covered, uncovered, and orphaned scenario IDs. Uncovered CP-* scenarios and orphaned IDs (referenced in tests but absent from every plan) always fail; strict additionally fails on uncovered NB-*/SD-*.",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir":    map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"plans":  map[string]any{"type": "string", "description": "Directory containing markdown test plans relative to dir (defaults to 'docs/test-plans')."},
					"strict": map[string]any{"type": "boolean", "description": "When true, uncovered NB-*/SD-* scenarios also fail the check (default: only uncovered CP-* fail; orphaned IDs always fail)."},
					"since":  map[string]any{"type": "string", "description": "Git ref scoping the PR view: only scenarios whose plan file changed since the ref count as uncovered (e.g. 'HEAD~1', a branch, a commit SHA). Orphaned IDs are always reported."},
				},
			},
		},
		{
			Name:        "qakit_audit",
			Description: "Scan a repository offline for silent test skips, lint/type suppressions, CI continue-on-error overrides, and invalid or expired qakit-waiver annotations. Configuration-gated skips with a valid qakit-optin comment (env=VAR reason=...) are listed in optIns and do not fail the audit. Findings accepted in .qakit.audit-baseline.json (when present) are reported as baselined and do not fail the audit.",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"exclude": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Optional relative paths, directory names, or globs to exclude from scanning.",
					},
					"no_baseline": map[string]any{
						"type":        "boolean",
						"description": "Ignore .qakit.audit-baseline.json and report every finding (default false: baselined findings are listed in baselinedFindings and do not fail the audit).",
					},
					"since": map[string]any{
						"type":        "string",
						"description": "Only report findings on lines changed since this git ref (e.g. 'HEAD~3', a branch, or a commit SHA). Requires the target dir to be inside a git work tree.",
					},
					"ratchet": map[string]any{
						"type":        "boolean",
						"description": "Fail if coverage thresholds (fail_under / coverageThreshold), audit baseline debt, or active waivers regressed compared to HEAD (or since).",
					},
				},
			},
		},
		{
			Name:        "qakit_explain",
			Description: "Explain a qakit audit rule (why it exists, how to fix it with before/after examples, and valid qakit-waiver / qakit-optin syntax), an embedded preset, an attachable module (what it installs and which tools it requires), or an offline guide (e.g. 'workflow', 'proof-standards', 'flaky', 'mcp', 'ci'). Omit rule to list all audit rules.",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"rule": map[string]any{
						"type":        "string",
						"description": "Audit rule name (e.g. 'skip-test', 'tautology-assert', 'empty-catch', 'ratchet-regression'), preset name (e.g. 'web-e2e'), module name (e.g. 'mutation'), or offline guide name (e.g. 'workflow', 'proof-standards', 'flaky', 'mcp', 'ci'). Omit to list every audit rule.",
					},
				},
			},
		},
		{
			Name:        "qakit_radar",
			Description: "Scan QA tools and dependencies against upstream registries (npm, PyPI, GitHub Releases, and optionally OSV.dev CVEs) and detect biome.json $schema drifts. Read-only, contacts external registries only when invoked.",
			Annotations: &ToolAnnotations{
				ReadOnlyHint:    boolPtr(true),
				DestructiveHint: boolPtr(false),
				IdempotentHint:  boolPtr(true),
				OpenWorldHint:   boolPtr(true),
			},
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir":             map[string]any{"type": "string", "description": "Target project or qakit repository directory (defaults to '.')."},
					"presets":         map[string]any{"type": "boolean", "description": "Scan all embedded preset templates under assets/presets/ (auto-enabled in a qakit checkout without a root package.json/pyproject.toml)."},
					"only":            map[string]any{"type": "string", "description": "Comma-separated filter by tool name, preset, or ecosystem (e.g. 'web-e2e,k6,python')."},
					"notes":           map[string]any{"type": "boolean", "description": "Fetch latest GitHub release notes for tools with available updates."},
					"security":        map[string]any{"type": "boolean", "description": "Query OSV.dev (keyless batch API) for known CVEs and check GitHub repo archived status."},
					"timeout_seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": 120, "description": "Per-request HTTP timeout in seconds (defaults to 15)."},
				},
			},
		},
		{
			Name:        "qakit_overlay_status",
			Description: "Inspect the pinned external team overlay commit in .qakit.overlay.lock and local cache state (100% offline and read-only; never contacts remote Git servers). A repository without an overlay returns {\"configured\": false} instead of an error.",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
				},
			},
		},
		{
			Name:        "qakit_init",
			Description: "Initialize QA skills, agent roles, domain presets, and AI client adapters in a repository (supports dry_run).",
			Annotations: mutatingAnnotations(true),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"preset": map[string]any{
						"type":        "string",
						"enum":        presets,
						"description": fmt.Sprintf("Preset name (%s). Omit to keep the preset from an existing .qakit.json, or the ai-overlay default on a fresh repository; stack detection only SUGGESTS a preset (pass it here to install it).", strings.Join(presets, ", ")),
					},
					"detect": map[string]any{
						"type":        "boolean",
						"description": "Suggest a preset from playwright.config, go.mod, Python project files (pyproject.toml, uv.lock, poetry.lock, setup.py, requirements.txt, ...), or package.json when preset is omitted (default true; the suggestion is reported, not installed — set false to silence it).",
					},
					"overlay": map[string]any{
						"type":        "string",
						"description": "Optional external team overlay directory path or Git URL (pass 'none' to clear).",
					},
					"adapters": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": fmt.Sprintf("AI client adapters (%s, or ['all']). Omit to keep adapters from an existing .qakit.json (default ['all']).", strings.Join(adapters, ", ")),
					},
					"modules": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "enum": modules},
						"description": fmt.Sprintf("Optional modules to attach during init (%s).", strings.Join(modules, ", ")),
					},
					"go_module": map[string]any{
						"type":        "string",
						"description": "Optional Go module path for go-api scaffolds (defaults to directory name).",
					},
					"dry_run": map[string]any{"type": "boolean", "description": "Preview planned changes without writing to disk."},
					"force":   map[string]any{"type": "boolean", "description": "Overwrite existing managed files (never overwrites local overlays)."},
					"git": map[string]any{
						"type":        "boolean",
						"description": "Create a Git repository with one initial commit of the files init wrote (default false over MCP, unlike the CLI; never creates a nested repository inside an existing work tree).",
					},
				},
			},
		},
		{
			Name:        "qakit_verify",
			Description: "Run the active preset's quality gates twice in a row (green twice) and report every gate execution as JSON. Narrow the run with `gates` or `tags`, or stop at the first failure with `fail_fast`. Long run: send a progressToken in `_meta` to receive notifications/progress per gate, and notifications/cancelled to stop it (the gate process tree is killed, result.cancelled=true). Custom verify.gates from .qakit.json run only when they match the version committed at HEAD; edited or uncommitted gates are refused.",
			Annotations: &ToolAnnotations{
				ReadOnlyHint:    boolPtr(false),
				DestructiveHint: boolPtr(false),
				IdempotentHint:  boolPtr(false),
				OpenWorldHint:   boolPtr(false),
			},
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"fail_fast": map[string]any{
						"type":        "boolean",
						"description": "Stop after the first failing gate run and report aborted=true instead of running the remaining gates.",
					},
					"gates": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Optional subset of gate names to run (unknown names are an error listing the available gates).",
					},
					"tags": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Optional tag selection: runs only gates tagged with any of these labels (declared as \"tags\" on verify.gates entries in .qakit.json) plus all untagged gates. A tag matching no gate is an error listing the available tags.",
					},
				},
			},
		},
		{
			Name:        "qakit_check",
			Description: "Run doctor, status, audit, and verify in one unified pass (100% offline for overlays; custom verify.gates must match committed HEAD). Streams progress notifications when progressToken is set and honors notifications/cancelled.",
			Annotations: &ToolAnnotations{
				ReadOnlyHint:    boolPtr(false),
				DestructiveHint: boolPtr(false),
				IdempotentHint:  boolPtr(true),
				OpenWorldHint:   boolPtr(false),
			},
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir":         map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"skip_doctor": map[string]any{"type": "boolean", "description": "Skip the doctor stage."},
					"skip_status": map[string]any{"type": "boolean", "description": "Skip the status drift stage."},
					"skip_audit":  map[string]any{"type": "boolean", "description": "Skip the audit stage."},
					"skip_verify": map[string]any{"type": "boolean", "description": "Skip the verify stage."},
					"fail_fast":   map[string]any{"type": "boolean", "description": "Stop on the first failing stage or gate."},
					"ratchet":     map[string]any{"type": "boolean", "description": "Enable audit --ratchet (block coverage/baseline/waiver regressions vs HEAD or since)."},
					"since":       map[string]any{"type": "string", "description": "Limit audit stage (and ratchet base) to changes since this git ref."},
					"tags": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Narrow the verify stage to gates tagged with any of these labels (declared as \"tags\" on verify.gates entries) plus all untagged gates.",
					},
				},
			},
		},
		{
			Name:        "qakit_sync",
			Description: "Safely update managed qakit files using .qakit.json SHA-256 digests and prune unmodified orphans.",
			Annotations: mutatingAnnotations(true),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir":     map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"dry_run": map[string]any{"type": "boolean", "description": "Preview sync actions without writing to disk."},
					"force":   map[string]any{"type": "boolean", "description": "Overwrite locally modified managed files."},
				},
			},
		},
		{
			Name:        "qakit_gen",
			Description: "Generate a single file following the active preset's conventions (test for all 13 code presets: web-e2e, api-only, vitest, python-pytest, go-api, web-scraping, mobile-e2e, llm-evals, pact, java-junit, java-playwright, dotnet-playwright, python-playwright; page for web-e2e; screen for mobile-e2e; fixture for web-e2e; data for any preset): runner imports, fixtures, and with the ci-diagnostics module attached, deterministic X-Request-ID/traceparent correlation headers. The path must be relative, stay inside the repository, and match the preset's test suffix; an existing file is refused unless force=true. The generated file is user code and is never tracked in .qakit.json.",
			Annotations: mutatingAnnotations(false),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"required":             []string{"path"},
				"properties": map[string]any{
					"dir":     map[string]any{"type": "string", "description": "Target repository directory containing .qakit.json (defaults to '.')."},
					"kind":    map[string]any{"type": "string", "enum": []string{"test", "page", "screen", "fixture", "data"}, "description": "Artifact kind (default \"test\"). page/fixture require the web-e2e preset; screen requires mobile-e2e; page/screen take a PascalCase class name as path."},
					"path":    map[string]any{"type": "string", "description": "Repository-relative target file, e.g. tests/api/login.spec.ts (for kind=page: the PascalCase class name, e.g. LoginPage)."},
					"name":    map[string]any{"type": "string", "description": "Optional test title (defaults to a title derived from the file name)."},
					"seed":    map[string]any{"type": "integer", "description": "Seed for kind=data (default 1; same seed produces byte-identical JSON)."},
					"count":   map[string]any{"type": "integer", "description": "Number of records for kind=data (default 3)."},
					"force":   map[string]any{"type": "boolean", "description": "Overwrite the target file if it already exists."},
					"dry_run": map[string]any{"type": "boolean", "description": "Render the template and report the result without writing the file."},
				},
			},
		},
		{
			Name:        "qakit_mutation",
			Description: "Run the mutation-testing runner for the active preset (stryker for vitest/web-e2e, mutmut for python-pytest, gremlins for go-api) and report the mutation score. With threshold > 0 the result fails when the score is below it. Requires the mutation module attached. Long run: honor notifications/cancelled. An unparseable score is an error, never a silent pass.",
			Annotations: &ToolAnnotations{
				ReadOnlyHint:    boolPtr(false),
				DestructiveHint: boolPtr(false),
				IdempotentHint:  boolPtr(false),
				OpenWorldHint:   boolPtr(false),
			},
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir":       map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"threshold": map[string]any{"type": "number", "minimum": 0, "maximum": 100, "description": "Minimum mutation score in percent (default 0: report only)."},
					"command":   map[string]any{"type": "string", "description": "Optional shell-split override of the mutation runner command."},
				},
			},
		},
		{
			Name:        "qakit_add",
			Description: "Attach one or more optional QA modules to an existing repository (.qakit.json).",
			Annotations: mutatingAnnotations(true),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"required":             []string{"modules"},
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"modules": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "enum": modules},
						"description": fmt.Sprintf("Modules to attach (%s).", strings.Join(modules, ", ")),
					},
					"dry_run": map[string]any{"type": "boolean", "description": "Preview changes without writing to disk."},
					"force":   map[string]any{"type": "boolean", "description": "Overwrite locally modified managed files."},
				},
			},
		},
		{
			Name:        "qakit_remove",
			Description: "Detach one or more QA modules from an existing repository and remove unmodified managed files.",
			Annotations: mutatingAnnotations(false),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"required":             []string{"modules"},
				"properties": map[string]any{
					"dir":     map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"modules": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Modules to detach."},
					"dry_run": map[string]any{"type": "boolean", "description": "Preview removal without modifying disk."},
					"force":   map[string]any{"type": "boolean", "description": "Remove locally modified managed orphans."},
				},
			},
		},
	}
}
