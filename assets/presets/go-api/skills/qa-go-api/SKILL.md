---
name: qa-go-api
description: Constraints for Go Web API testing with net/http/httptest, strict JSON contracts, race-safe execution, and table-driven negative coverage.
---

# Go Web API QA Constraints

## Non-Negotiable Rules
- **In-Process by Default:** Prefer `net/http/httptest.NewServer` or `httptest.NewRecorder` over external live servers so tests stay fast, parallel, and deterministic.
- **Strict Response Contracts:** Validate HTTP status code, `Content-Type`, and JSON payload structure (use `json.NewDecoder` with `DisallowUnknownFields()` for owned API contracts) — never assert only `status == 200`.
- **Table-Driven Coverage:** Group happy-path, boundary, and negative cases (`400`, `401`, `403`, `404`, `405`) in table-driven `t.Run(...)` subtests.
- **Cleanup Hygiene:** Always register teardown with `t.Cleanup(...)` (e.g., `t.Cleanup(srv.Close)`) and close response bodies (`defer resp.Body.Close()`). Never use ad-hoc `time.Sleep` for synchronization.
- **Race-Safe & Green Twice:** Every test change must pass `go vet ./...` and `go test -race -count=2 ./...` (or `go test -count=2 ./...` on Windows without CGO).
- **No Secret Leakage:** Never log raw bearer tokens, API keys, or session cookies in `t.Logf` / `t.Fatalf` output.
