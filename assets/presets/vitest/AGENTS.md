# AGENTS.md (Project Overlay — vitest)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **Source (`src/`):** Pure domain modules and service units under test.
- **Tests (`tests/`):** Vitest unit and integration specs (`*.test.ts`).

## 2. Verification Commands (Quality Gates)
- **Lint (Biome):** `npm run lint`
- **Typecheck:** `npm run typecheck`
- **Test (single run):** `npm test`
- **Test (green twice in a row):** `npm test && npm test`
- **Runtime:** Node.js 20.19+ with Vitest.

## 3. Environment & Auth Notes
- Unit tests must run completely offline with zero external credentials or live network access.

## 4. Architecture Conventions
- Keep mocks and fake timers scoped per test (`restoreMocks: true`, `clearMocks: true`, `unstubGlobals: true`).
- Prefer `test.each` for boundary matrices and assert concrete domain outputs or typed errors.
- **CLI & menus:** Build project menus and helper CLIs with `@clack/prompts` in `scripts/`. Every prompt needs a flag equivalent; without a TTY (CI, AI agents) never wait for input.
- **Random data:** Generate it only with `@faker-js/faker` (no `Math.random()` helpers). Set the seed explicitly and print it on failure so a red run can be reproduced.

## 5. Known Legacy Exceptions
- *(Document intentional exceptions here.)*
