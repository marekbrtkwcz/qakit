---
name: flaky-quarantine
description: Time-bounded flaky-gate quarantine (.qakit.quarantine.json) and qa-flaky-quarantine skill so known flaky gates stay visible without blocking merges until their expiry date.
---

Compatible with every preset. Adds the `qa-flaky-quarantine` skill and an unmanaged
`.qakit.quarantine.json` starter file (`managed: false`) honored by `qakit verify`.
Active entries keep running the quarantined gate without blocking CI; once `expires`
passes, `qakit verify` fails again until the gate is stabilized and removed. Manage
entries with `qakit quarantine list|add|remove|prune` (validated, and it refuses to
mutate outside a terminal without `--yes`) instead of hand-editing the file.
