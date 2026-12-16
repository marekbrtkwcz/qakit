---
name: ci-pipeline
description: GitHub Actions workflow with quality gates tailored to the active preset (managed file).
---

Compatible with every preset. Every workflow runs a `qakit` job (`qakit status`
drift check and `qakit audit` silent-skip/waiver scan, using the qakit version
pinned in `.qakit.json`); presets with a dedicated workflow add their own
lint/typecheck/test jobs next to it (web-scraping, java-junit, java-playwright,
dotnet-playwright, python-playwright included). With the repository variable
`QAKIT_CODE_SCANNING=true`, the audit SARIF report is uploaded to GitHub code
scanning (PR annotations on the offending line).

Non-GitHub CI: `files/ci-variants/.gitlab-ci.yml` and
`files/ci-variants/azure-pipelines.yml` are unmanaged starter templates — copy
them to the repository root and point the runner image at one that provides your
preset's toolchain; they run the same `qakit status` / `qakit audit` /
`qakit verify --rounds 2` contract.
