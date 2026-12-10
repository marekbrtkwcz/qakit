---
name: qa-go-api
description: Constraints for Go Web API testing with net/http/httptest, strict JSON contracts, t.Context()/timeouts, fuzzing & benchmarks, race-safe execution, and golangci-lint gates.
---

# Go Web API QA Constraints

## Non-Negotiable Rules
- **In-Process by Default:** Prefer `net/http/httptest.NewServer` or `httptest.NewRecorder` over external live servers so tests stay fast, parallel, and deterministic.
- **Strict Response Contracts:** Validate HTTP status code, `Content-Type`, and JSON payload structure (use `json.NewDecoder` with `DisallowUnknownFields()` for owned API contracts) — never assert only `status == 200`.
- **Table-Driven Coverage:** Group happy-path, boundary, and negative cases (`400`, `401`, `403`, `404`, `405`) in table-driven `t.Run(...)` subtests.
- **Contexts & Explicit Timeouts:** Always build requests with `http.NewRequestWithContext(t.Context(), ...)` (Go 1.24+) and configure an explicit `Timeout` on `http.Client` — never use bare `http.DefaultClient` (no timeout) in tests.
- **Fuzzing & Benchmarks:** Add `testing.F` fuzz targets for request/JSON parsers and `testing.B` benchmarks for hot/critical handlers so regressions surface deterministically.
- **Cleanup Hygiene:** Always register teardown with `t.Cleanup(...)` (e.g., `t.Cleanup(srv.Close)`) and close response bodies (`defer resp.Body.Close()`). Never use ad-hoc `time.Sleep` for synchronization.
- **Race-Safe, Lint & Green Twice:** Every test change must pass `go vet ./...`, `golangci-lint run ./...` (automatically included in `qakit verify` when `.golangci.yml` and `golangci-lint` are present), and `go test -race -count=2 ./...` (or `go test -count=2 ./...` on Windows without CGO).
- **No Secret Leakage:** Never log raw bearer tokens, API keys, or session cookies in `t.Logf` / `t.Fatalf` output.
