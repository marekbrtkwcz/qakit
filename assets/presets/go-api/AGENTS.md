# AGENTS.md (Project Overlay — Go Web API)

> Owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills.

## 1. Domain Glossary
- Add key domain entities, error codes, and HTTP endpoints owned by this service.

## 2. Verification Commands (Quality Gates)
- **Vet / Static check:** `go vet ./...`
- **Lint:** `golangci-lint run ./...`
- **Test (single run):** `go test ./...`
- **Test (green twice in a row with race detector):** `go test -race -count=2 ./...` (on Windows without CGO/gcc: `go test -count=2 ./...`)

## 3. Environment & Auth Notes
- Handler and contract tests use `net/http/httptest` in-process with zero external network dependencies.
- When running against a live staging environment (`API_BASE_URL`), never commit real credentials or log raw `Authorization` headers / cookies.
- Security regression tests (when `security-reg` is attached) require `QAKIT_SEC_ALLOWLIST` to explicitly list the target origin.

## 4. Architecture Conventions
- `internal/api/` holds HTTP handlers, router wiring, and co-located `*_test.go` suites.
- Use table-driven tests, `t.Cleanup(...)` for teardown, and strict JSON decoding (`DisallowUnknownFields`) for response contracts.

## 5. Known Legacy Exceptions
- Document approved legacy endpoints or header deviations here so `qa-review` does not flag them as blockers.
