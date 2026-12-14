# QA Conventions

This repository keeps its rules in [AGENTS.md](AGENTS.md): domain glossary,
quality gates, test conventions, and legacy exceptions. `.aider.conf.yml` adds
both files to every session through `read:`, so they are in context without a
manual `/read`. If you start Aider with a different config file, run
`/read AGENTS.md` first.
