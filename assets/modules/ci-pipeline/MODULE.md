---
name: ci-pipeline
description: GitHub Actions workflow with quality gates tailored to the active preset (managed file).
---

Compatible with every preset. Every workflow runs a `qakit` job (`qakit status`
drift check and `qakit audit` silent-skip/waiver scan, using the qakit version
pinned in `.qakit.json`); presets with a dedicated workflow add their own
lint/typecheck/test jobs next to it.
