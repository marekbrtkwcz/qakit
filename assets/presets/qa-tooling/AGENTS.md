# AGENTS.md (Project Overlay — qa-tooling)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **Core (`src/core/`):** Pure QA utility logic (report parsers, test-data builders, contract helpers) with Zod validation.
- **CLI (`src/cli.ts`):** Flag-first entrypoint returning exit codes (`0` ok, `1` failure, `2` invalid input) with `--json` support.
- **Tests (`tests/`):** In-process Vitest suites verifying core logic and CLI exit codes.

## 2. Verification Commands (Quality Gates)
- **Lint (Biome):** `npm run lint`
- **Typecheck:** `npm run typecheck`
- **Test (single run):** `npm test`
- **Test (green twice in a row):** `npm test && npm test`
- **Runtime:** Node.js 20.19+ with Vitest.

## 3. Environment & Auth Notes
- Keep credentials in `.env` (gitignored); guard any destructive seeding/cleanup commands behind `--dry-run` and an explicit environment allowlist.

## 4. Architecture Conventions
- Keep `src/core/` free of `process.exit`, `process.stdout`, and implicit global state so all helpers and CLI handlers are unit-testable in-process.
- Validate all external payloads and CLI config files with Zod schemas.
- **CLI & menus:** Build project menus and helper CLIs with `@clack/prompts` in `scripts/`. Every prompt needs a flag equivalent; without a TTY (CI, AI agents) never wait for input.
- **Random data:** Generate it only with `@faker-js/faker` (no `Math.random()` helpers). Set the seed explicitly and print it on failure so a red run can be reproduced.

## 5. Known Legacy Exceptions
- *(Document intentional exceptions here.)*
