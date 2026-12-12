---
name: bug-triage
description: Root-cause analysis (RCA) and bug-triage workflow with read-only qa-triage role, qa-bug-triage skill, and docs/bug-reports/TEMPLATE.md.
---

Compatible with every preset. Adds the read-only `qa-triage` role, the `qa-bug-triage`
skill, and an unmanaged `docs/bug-reports/TEMPLATE.md` report template so teams can run
a disciplined bugfix loop: `qa-triage` (RCA) -> `qa-writer` (failing regression test) ->
minimal fix -> `qakit verify` (green twice) -> `qa-review`.
