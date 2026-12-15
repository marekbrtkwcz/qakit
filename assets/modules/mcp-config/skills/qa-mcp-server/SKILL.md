---
name: qa-mcp-server
description: Use the local qakit MCP stdio server for deterministic drift checks, diffs, preset/module scaffolding, and QA role prompts.
---

# Using `qakit mcp` (Constraints Only)

## Available Primitives
- **Tools:** `qakit_doctor`, `qakit_doctor_fix`, `qakit_list`, `qakit_status`, `qakit_diff`, `qakit_audit`, `qakit_explain`, `qakit_check`, `qakit_overlay_status`, `qakit_init` (`dry_run: true` first), `qakit_verify`, `qakit_sync`, `qakit_add`, `qakit_remove`.
- **Resources:** Read embedded skills (`qakit://skills/<name>`), agent roles (`qakit://agents/<name>`), preset overlays (`qakit://presets/<name>/AGENTS.md`), and module docs (`qakit://modules/<name>`).
- **Prompts:** Invoke `qa-planner`, `qa-writer`, `qa-refactor`, `qa-review`, `qa-flaky-hunter`, `qa-test-gap`, `qa-triage`, `qa-ux-auditor`, `qa-security-auditor` with `task` and `dir` arguments to auto-attach the local `AGENTS.md` overlay.

## Safety Rules
- Always run `qakit_init`, `qakit_sync`, `qakit_add`, or `qakit_remove` with `dry_run: true` before applying writes unless explicitly instructed otherwise.
- Prefer `qakit_status` and `qakit_diff` over ad-hoc file comparisons when checking manifest drift.
- **Committed custom gates:** Over MCP, `qakit_verify` and `qakit_check` only execute custom `verify.gates` that match `.qakit.json` committed at `HEAD` — commit gate changes before running them over MCP.
- **Offline overlay policy:** MCP tools never perform unapproved remote Git fetches (`qakit_overlay_status` is strictly offline; run `qakit overlay update` in the CLI to refresh remote overlays).

## Optional: Pairing with Live Browser / App MCP
To let coding agents inspect the live UI and verify real locators while authoring deterministic tests, you can add a live browser/app server alongside `qakit` in your repo-owned `.mcp.json`:
- **Playwright MCP (Web):** `"playwright": { "command": "npx", "args": ["-y", "@playwright/mcp@latest"] }`
- **e2e MCP (Web / Mobile / Desktop):** `"e2e": { "command": "npx", "args": ["e2e", "mcp"] }`
