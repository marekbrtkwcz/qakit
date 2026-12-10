---
name: qa-qa-tooling
description: Enforce internal QA CLI and test-harness engineering standards — pure testable core decoupled from I/O, flag-first CLI with --json and explicit exit codes, Zod input validation, and dry-run safety for destructive actions.
---

# Internal QA Tooling Standards (Constraints Only)

## Architecture
- **Pure Core (`src/core/`):** Keep parsing, validation, report aggregation, and data-generation logic pure and decoupled from `process.argv`, `process.stdout`, and `process.exit`.
- **Thin Flag-First CLI (`src/cli.ts`):** Accept explicit flags, support `--json` for machine-readable output and `NO_COLOR`, and return explicit numeric exit codes (`0` success, `1` runtime/check failure, `2` usage/validation error) via injected I/O so the CLI is testable in-process.
- **Schema-Validated Inputs:** Validate external JSON/YAML configs, environment variables, and report payloads with Zod before executing actions.
- **Safe By Default:** Any tool that seeds, mutates, or resets shared environments MUST support `--dry-run` and enforce an explicit environment allowlist.

## Non-Negotiable Bans
- **No `process.exit()` in Core Logic:** Only the top-level binary entrypoint may call `process.exit(code)`; library and handler functions return exit codes or typed errors.
- **No Hardcoded Credentials or Environment URLs:** Read secrets and target URLs from environment variables or CLI flags; redact tokens from logs and error output.
- **No Untested Utility Scripts:** Every CLI subcommand and helper must have deterministic Vitest tests covering happy paths, invalid inputs, and non-zero exit codes.
- **Lint & Green Twice:** Every change must pass `npm run lint` (Biome), `npm run typecheck`, and 2 consecutive `npm test` runs.
