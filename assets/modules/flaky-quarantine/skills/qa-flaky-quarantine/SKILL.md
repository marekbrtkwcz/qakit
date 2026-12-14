---
name: qa-flaky-quarantine
description: Manage time-bounded flaky-gate quarantine entries in .qakit.quarantine.json with mandatory owner, expiry date, reason, and qa-flaky-hunter follow-up.
---

# QA Flaky Quarantine (Constraints Only)

## Non-Negotiable Rules
- **Quarantine Is Temporary Debt, Never a Fix:** Only quarantine a gate after `qakit verify` flags it in `flakyGates` and an issue is opened for `qa-flaky-hunter` -> `qa-writer` stabilization.
- **Required Metadata:** Every entry in `.qakit.quarantine.json` MUST include `gate`, `owner` (`@handle`), `expires` (`YYYY-MM-DD`, max 14 days recommended; `qakit verify` rejects any date more than 30 days ahead), and `reason` (tracking ticket + observed symptom).
- **Still Runs on Every Verify:** Quarantined gates are NOT skipped — `qakit verify` keeps executing them so flakiness rates stay visible while preventing merge-queue blockage until `expires`.
- **Humans Add Entries, Agents Do Not:** The `hooks` module blocks agent file-edit tools from creating or editing `.qakit.quarantine.json`, `qakit_verify` over MCP only honors entries committed at `HEAD`, and `qakit audit --ratchet` fails when entries are added or an `expires` date is pushed later. Propose a quarantine entry to a human instead of writing one; the human records it with `qakit quarantine add --gate <name> --owner @you --expires YYYY-MM-DD --reason "..."` (needs a terminal or an explicit `--yes`), and `qakit quarantine list|prune` keeps the file honest.
- **Expired Entries Block Again:** Once `expires` passes, `qakit verify` fails with `expiredQuarantine`. Never silently bump `expires` without documented progress from `qa-flaky-hunter`; fix the test and delete the entry.
