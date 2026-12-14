package adapter

import (
	"github.com/marekbrtkwcz/qakit/assets"
)

// aiderConventions points Aider at the single source of truth. Aider has no
// AGENTS.md support: it reads a conventions file only when the path is added to
// the session (`/read`) or listed under `read:` in a config file, so the adapter
// ships both.
const aiderConventions = "# QA Conventions\n\n" +
	"This repository keeps its rules in [AGENTS.md](AGENTS.md): domain glossary,\n" +
	"quality gates, test conventions, and legacy exceptions. `.aider.conf.yml` adds\n" +
	"both files to every session through `read:`, so they are in context without a\n" +
	"manual `/read`. If you start Aider with a different config file, run\n" +
	"`/read AGENTS.md` first.\n"

const aiderConf = "# qakit: keep the project rules in context for every Aider session.\n" +
	"read:\n" +
	"  - AGENTS.md\n" +
	"  - CONVENTIONS.md\n"

type aiderAdapter struct{}

func (aiderAdapter) Name() string { return "aider" }

// Render emits the shared layout plus the two Aider-specific files. Both are
// unmanaged: a repository-owned `.aider.conf.yml` often already carries model or
// `test-cmd` settings, and qakit must never overwrite it.
func (aiderAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	files := sharedAgentsFiles(bundle)
	files = append(files,
		PlannedFile{
			Path:    "CONVENTIONS.md",
			Content: []byte(aiderConventions),
			Managed: false,
		},
		PlannedFile{
			Path:    ".aider.conf.yml",
			Content: []byte(aiderConf),
			Managed: false,
		},
	)
	return files, nil
}
