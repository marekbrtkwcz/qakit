# 🧪 qakit (v0.1)

Portable QA engineering process, skills, and AI client adapters packaged as a single Go binary (`//go:embed`).

## 🔌 Supported AI Client Adapters
- `agy` — `AGENTS.md`, `.agents/skills/` (Google Antigravity)
- `claude` — `CLAUDE.md` (`@AGENTS.md`), `.claude/skills/`, `.claude/agents/`
- `gemini` — `GEMINI.md` (`@./AGENTS.md`), `.agents/skills/`
- `vibe` — `AGENTS.md`, `.agents/skills/`, `.vibe/agents/*.toml`, `.vibe/prompts/*.md`
- `codex` — `AGENTS.md`, `.agents/skills/`

Shared files (`AGENTS.md` and `.agents/skills/`) are automatically deduplicated when multiple adapters are enabled. `AGENTS.md` is marked `managed: false` in `.qakit.json` and is never overwritten once present.

## 🚀 Quick Start

```bash
# Build
go build -o qakit ./cmd/qakit

# Check local environment (runtimes + AI CLIs)
./qakit doctor
./qakit doctor --check git,go,agy,claude,gemini,vibe,codex

# Interactive TUI wizard (in a TTY with no flags)
./qakit init

# Preview installation (flag-first / dry-run)
./qakit init --preset ai-overlay --adapters all --dry-run

# Apply to a target repository
./qakit init --preset ai-overlay --adapters claude,gemini,vibe,codex --dir ./path/to/repo

# Check drift against .qakit.json (read-only, non-zero exit on drift for CI)
./qakit status --dir ./path/to/repo

# Safely update managed files later (checks SHA-256 in .qakit.json)
./qakit sync --dir ./path/to/repo --dry-run
./qakit sync --dir ./path/to/repo

# CI / plain ASCII output (or set NO_COLOR=1)
./qakit doctor --plain
```

## 🛡️ Quality Gates

```bash
go test -race -count=2 ./...
```

## 🗺️ Roadmap & Architecture

See [docs/ROADMAP.md](docs/ROADMAP.md) for the full architecture, adapter mapping, manifest contract, and phased plan (`v0.1.0` → `v0.4+`).
