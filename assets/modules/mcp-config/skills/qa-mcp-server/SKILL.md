---
name: qa-mcp-server
description: Use the local qakit MCP stdio server for deterministic drift checks, diffs, preset/module scaffolding, and QA role prompts.
---

# Using `qakit mcp` (Constraints Only)

## Available Primitives
- **Tools:** `qakit_doctor`, `qakit_list`, `qakit_status`, `qakit_diff`, `qakit_audit`, `qakit_overlay_status`, `qakit_init` (`dry_run: true` first), `qakit_verify`, `qakit_sync`, `qakit_add`, `qakit_remove`.
- **Resources:** Read embedded skills (`qakit://skills/<name>`), agent roles (`qakit://agents/<name>`), preset overlays (`qakit://presets/<name>/AGENTS.md`), and module docs (`qakit://modules/<name>`).
- **Prompts:** Invoke `qa-planner`, `qa-writer`, `qa-refactor`, `qa-review`, `qa-triage`, `qa-ux-auditor` with `task` and `dir` arguments to auto-attach the local `AGENTS.md` overlay.

## Safety Rules
- Always run `qakit_init`, `qakit_sync`, `qakit_add`, or `qakit_remove` with `dry_run: true` before applying writes unless explicitly instructed otherwise.
- Prefer `qakit_status` and `qakit_diff` over ad-hoc file comparisons when checking manifest drift.
