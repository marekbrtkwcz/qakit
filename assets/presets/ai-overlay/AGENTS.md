# AGENTS.md (Project Overlay)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- Add key business terms and entities specific to this project.

## 2. Verification Commands (Quality Gates)
- **Lint:** `<fill in, e.g. pnpm lint / golangci-lint run>`
- **Test (single run):** `<fill in, e.g. pnpm test / go test ./...>`
- **Test (green twice in a row):** `<fill in, e.g. npx playwright test --repeat-each=2 / go test -race -count=2 ./...>`

## 3. Environment & Auth Notes
- Document test accounts, auth flows, environment allowlists, and how secrets are injected (never commit real secrets).

## 4. Architecture Conventions
- Document where tests, fixtures, Page Objects, API clients, and schemas live in this repo.

## 5. Known Legacy Exceptions
- List approved deviations from standard QA rules so reviewers do not flag them as blockers.
