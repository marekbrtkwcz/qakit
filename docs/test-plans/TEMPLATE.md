# Test Plan: <feature-or-flow>

> Save feature test plans as `docs/test-plans/<feature>.md` before writing test code (`qa-planner` -> `qa-writer` -> `qa-refactor` -> `qa-review`).

## 1. Scope & Target
- **Feature / Endpoint / Flow:** `<description>`
- **Spec / Source:** `<OpenAPI path, ticket, or UI route>`

## 2. Preconditions & Test Data
- **Environment / Base URL:** `<BASE_URL / API_BASE_URL>`
- **Auth & Fixtures:** `<synthetic test users, storageState, or seeded records>`

## 3. Risk-Based Scenarios

### Critical Path (`CP-*`)
| ID | Scenario | Input / Steps | Verification Oracle |
| :--- | :--- | :--- | :--- |
| `CP-01` | `<primary happy path>` | `<steps>` | `<HTTP status, Zod schema, UI state, DB/API side effect>` |

### Negative & Boundary (`NB-*`)
| ID | Scenario | Input / Boundary | Verification Oracle |
| :--- | :--- | :--- | :--- |
| `NB-01` | `<invalid input or auth denial>` | `<payload / precondition>` | `<4xx status / RFC 7807 error / validation message>` |

### State & Data Integrity (`SD-*`)
| ID | Scenario | Concurrent / State Action | Verification Oracle |
| :--- | :--- | :--- | :--- |
| `SD-01` | `<idempotency, cleanup, or reload persistence>` | `<repeated request or state check>` | `<no duplicate side effects, consistent persisted state>` |

## 4. Out of Scope
- `<explicitly excluded flows, load profiles, or legacy exceptions from AGENTS.md>`
