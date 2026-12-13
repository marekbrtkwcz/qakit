---
name: contract-openapi
description: OpenAPI schema contract testing skill (qa-contract-openapi) using Schemathesis or Dredd plus starter spec and contract test templates to catch API schema drift.
---

Compatible with every preset (complements consumer-driven `pact`). Adds the
`qa-contract-openapi` skill so `qa-planner` treats `openapi.yaml`/`openapi.json`
as an authoritative test specification and `qa-writer` validates live or in-process
endpoints with Schemathesis or Dredd, plus starter templates for `python-pytest`,
`vitest`, and `go-api`.
