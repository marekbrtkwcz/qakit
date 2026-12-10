# 🧪 qakit

Portable QA engineering process, skills, domain presets, and AI client adapters packaged as a single Go binary (`//go:embed`).

## 📦 Presets

| Preset | Description |
| :--- | :--- |
| `ai-overlay` | Portable QA skills (`qa-quality-gates`, `qa-workflow-routing`), 4 pipeline roles (`qa-planner`, `qa-writer`, `qa-refactor`, `qa-review`), and local `AGENTS.md` overlay. |
| `web-e2e` | Playwright + TypeScript + Zod scaffold (3-layer API client, Page Objects, `qa-web-e2e` skill). |
| `perf-k6` | Grafana k6 + TypeScript scenario with switchable profiles (`smoke`/`load`/`stress`/`spike`/`soak`), `SharedArray`, URL tag cardinality control, and `qa-perf-k6` skill. |
| `api-only` | Lightweight Node.js + TypeScript + Zod API & contract testing scaffold (`qa-api-testing` skill). |
| `go-api` | Go Web API + `net/http/httptest` contract testing scaffold (`qa-go-api` skill, strict JSON decoding, `go vet` + `go test -race -count=2` gates). |

## 🧩 Attachable Modules (`qakit add`)

| Module | Compatible Presets | What It Adds |
| :--- | :--- | :--- |
| `ux-wcag` | `ai-overlay`, `web-e2e` | `qa-ux-wcag` skill, `qa-ux-auditor` heuristic role, and Playwright + `@axe-core/playwright` starter test (for `web-e2e`). |
| `security-reg` | `ai-overlay`, `api-only`, `go-api`, `web-e2e` | `qa-security-reg` skill and preset-tailored security regression baseline with `QAKIT_SEC_ALLOWLIST` kill switch. |
| `ci-pipeline` | All presets | Managed GitHub Actions workflow (`.github/workflows/qa-quality-gates.yml`) tailored to the active preset. |
| `mcp-config` | All presets | Starter `.mcp.json` configuration and `qa-mcp-server` skill wiring AI clients to `qakit mcp`. |
| `hooks` | All presets | Claude Code hooks enforcing QA gates deterministically: a PreToolUse kill switch blocking heavy k6 profiles (any casing/quoting, `--vus`/`--duration` thresholds, Bash/PowerShell/k6 MCP) and a Stop hook running the preset's lint/test gates (`.claude/settings.json` + `.claude/hooks/`). |

## 🔌 Supported AI Client Adapters
- `agy` — `AGENTS.md`, `.agents/skills/` (Google Antigravity)
- `claude` — `CLAUDE.md` (`@AGENTS.md`), `.claude/skills/`, `.claude/agents/`
- `codex` — `AGENTS.md`, `.agents/skills/`
- `copilot` — `.github/copilot-instructions.md`, `.github/agents/*.agent.md`, `.agents/skills/` (GitHub Copilot)
- `gemini` — `GEMINI.md` (`@./AGENTS.md`), `.agents/skills/`
- `vibe` — `AGENTS.md`, `.agents/skills/`, `.vibe/agents/*.toml`, `.vibe/prompts/*.md`

Shared files (`AGENTS.md` and `.agents/skills/`) are automatically deduplicated. Local overlays (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.github/copilot-instructions.md`, and starter project files) are marked `managed: false` in `.qakit.json` and are never overwritten (even with `--force`) or recreated if intentionally deleted. SHA-256 digests normalize CRLF/LF line endings so Windows checkouts never cause false drift.

## 🚀 Quick Start

```bash
# Install via Go (or download a release archive from GitHub Releases)
go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest

# Check local environment (runtimes + AI CLIs + optional MCP stdio check; --dir auto-promotes preset requirements)
qakit doctor
qakit doctor --dir ./path/to/repo
qakit doctor --check git,go,golangci-lint,node,k6,agy,claude,gemini,vibe,codex,copilot,mcp

# Browse available presets, modules, and adapters
qakit list

# Interactive TUI wizard (in a TTY with no flags)
qakit init

# Preview or initialize a domain preset (flag-first; --go-module sets module path for go-api)
qakit init --preset web-e2e --adapters all --dry-run
qakit init --preset web-e2e --adapters agy,claude,codex --dir ./path/to/repo
qakit init --preset go-api --go-module github.com/acme/orders-api --dir ./path/to/repo

# Attach or detach optional modules (with or without leading '+')
qakit add ux-wcag security-reg ci-pipeline --dir ./path/to/repo --dry-run
qakit add ux-wcag security-reg ci-pipeline --dir ./path/to/repo
qakit remove ux-wcag --dir ./path/to/repo

# Check drift and inspect unified diffs before syncing (read-only)
qakit status --dir ./path/to/repo
qakit diff --dir ./path/to/repo
# Exit codes: 0 = clean, 2 = drift (status), 3 = sync conflicts, 4 = verify failed, 1 = runtime error

# Run the preset's quality gates twice in a row ("green twice") and report as JSON
qakit verify --dir ./path/to/repo
qakit verify --dir ./path/to/repo --json

# Safely update managed files and prune unmodified orphans
qakit sync --dir ./path/to/repo --dry-run
qakit sync --dir ./path/to/repo

# CI / plain ASCII or machine-readable JSON output (or set NO_COLOR=1)
qakit status --plain
qakit status --json

# Run as an MCP server over stdio (Tools, Resources, Prompts)
qakit mcp
```

## 🤖 MCP Server (`qakit mcp`)

`qakit` includes a zero-dependency **Model Context Protocol (MCP)** server over `stdio` exposing:
- **Tools:** `qakit_doctor`, `qakit_list`, `qakit_status`, `qakit_diff`, `qakit_init`, `qakit_verify`, `qakit_sync`, `qakit_add`, `qakit_remove`
- **Resources:** embedded skills (`qakit://skills/<name>`), agent roles (`qakit://agents/<name>`), preset overlays (`qakit://presets/<name>/AGENTS.md`), and module docs (`qakit://modules/<name>`)
- **Prompts:** QA roles (`qa-planner`, `qa-writer`, `qa-refactor`, `qa-review`, `qa-ux-auditor`) with optional `task` and `dir` arguments that automatically attach the repository's local `AGENTS.md`

Attach the starter `.mcp.json` and `qa-mcp-server` skill to any initialized repo:

```bash
qakit add mcp-config --dir ./path/to/repo
qakit doctor --check mcp
```

Generated `.mcp.json` (project-level format used by **Claude Code** and compatible MCP clients):

```json
{
  "mcpServers": {
    "qakit": {
      "command": "qakit",
      "args": ["mcp"]
    }
  }
}
```

For clients that store MCP config outside the repository root, copy the same `"qakit"` server entry into your client's config file (e.g. `claude_desktop_config.json` for Claude Desktop, or `.vibe/config.toml` for Mistral Vibe).

## 🛡️ Quality Gates

```bash
go vet ./...
golangci-lint run ./...
go test -race -count=2 ./...
```

## 🗺️ Roadmap, Architecture & License

See [docs/ROADMAP.md](docs/ROADMAP.md) for the full architecture, adapter mapping, manifest contract, and phased plan (`v0.1.0` → `v0.4+`). Licensed under the [MIT License](LICENSE).
