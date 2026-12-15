# Feature: <Feature Name>

> Maintained by the repository (`managed: false`). Update whenever routes, personas, or verification contracts change.

## Sub-features
- <Sub-feature 1>
- <Sub-feature 2>

## How to Reach It (User POV)
- **Entry / Route:** `<URL, screen, endpoint, or CLI command>`
- **Account / Role:** `<anonymous | standard user | admin>`
- **Prerequisites / Seed:** `<env vars, seed command, or fixture>`

## Pinned Tests & Traceability
- **Test plan:** `docs/test-plans/<feature>.md` (`CP-1`, `NB-1`, `SD-1`)
- **Automated specs:** `<path/to/spec>`
- **Key locators / contracts:** `<stable roles, test IDs, or API schemas>`

## Proof & Side Effects
- **Visible outcome:** `<what the user sees on screen or in response>`
- **Persisted side effects:** `<DB row, file written, webhook/email sent>`

## Exploratory Charters (Bug Bash)
- `<Persona/posture>: explore <flow> with <edge case> and verify <outcome>`
- `<Viewport/error>: test <flow> under <network/validation failure> and verify recovery`

## Gotchas
- `<Known local-dev caveat that looks broken but is expected>`
