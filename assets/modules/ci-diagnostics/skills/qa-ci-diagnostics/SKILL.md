---
name: qa-ci-diagnostics
description: Enforce actionable CI failure artifacts (Playwright trace retain-on-failure, fail on pageerror/console.error, X-Request-ID/traceparent correlation, and PII/token scrubbing before upload).
---

# QA CI Failure Diagnostics & Observability (Constraints Only)

## Non-Negotiable Rules
- **Capture Rich Artifacts Only When Needed:** In Playwright CI configs, set `trace: "retain-on-failure"`, `screenshot: "only-on-failure"`, and `video: "retain-on-failure"`. Never run with `trace: "off"` in CI and never keep videos for passing tests. (With `retries: 0` — required by the zero-retry anti-flakiness rule — `on-first-retry` would never record a single trace, so `retain-on-failure` is the setting that actually captures failures.)
- **Fail on Uncaught Browser Errors:** Attach `page.on("pageerror", ...)` and `page.on("console", ...)` error listeners in test fixtures so uncaught JS exceptions and unexpected `console.error` calls fail the test loudly instead of hiding behind a passing UI assertion.
- **Correlate Every Test With Backend Logs:** Attach a deterministic `X-Request-ID` (derived from test name + attempt) and W3C `traceparent` header to outbound API calls and print that ID in failure output so engineers can jump straight to matching backend logs/traces.
- **Scrub Secrets & PII Before Upload:** Never upload raw `Authorization`, `Cookie`, `Set-Cookie`, API keys, or customer PII in HAR files, trace zips, or CI logs. Redact sensitive headers before persisting diagnostic bundles.
- **Keep CI Logs Concise & Actionable:** Emit JUnit XML and SARIF reports alongside failure traces, prefer WebP screenshots (`Playwright 1.62+`) for smaller artifacts, and use concise CI/agent reporters (such as Playwright's `failures-only` reporter from `v1.65`) so passing tests do not drown out the failure diagnostics.
