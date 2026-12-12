package engine

import (
	"slices"
	"testing"
)

func TestListVerboseModulesClassifyInstalledContent(t *testing.T) {
	res, err := ListVerbose()
	if err != nil {
		t.Fatalf("ListVerbose: %v", err)
	}
	mods := map[string]VerboseModuleInfo{}
	for _, m := range res.Modules {
		mods[m.Name] = m
	}

	bt := mods["bug-triage"]
	if !slices.Contains(bt.Skills, "qa-bug-triage") || !slices.Contains(bt.Agents, "qa-triage") {
		t.Fatalf("bug-triage skills/agents = %v / %v", bt.Skills, bt.Agents)
	}
	if !slices.Equal(bt.UnmanagedFiles, []string{"docs/bug-reports/TEMPLATE.md"}) {
		t.Fatalf("bug-triage unmanaged files = %v", bt.UnmanagedFiles)
	}
	if len(bt.ManagedFiles) != 0 {
		t.Fatalf("bug-triage managed files = %v, want none", bt.ManagedFiles)
	}

	gh := mods["git-hooks"]
	if !slices.Equal(gh.ManagedFiles, []string{".githooks/pre-commit", ".githooks/pre-push"}) {
		t.Fatalf("git-hooks managed files = %v", gh.ManagedFiles)
	}

	ux := mods["ux-wcag"]
	if !slices.Contains(ux.UnmanagedFiles, "tests/a11y.spec.ts (web-e2e)") {
		t.Fatalf("ux-wcag preset-specific file missing: %v", ux.UnmanagedFiles)
	}

	for _, m := range res.Modules {
		for _, f := range append(append([]string{}, m.ManagedFiles...), m.UnmanagedFiles...) {
			if f == "MODULE.md" {
				t.Fatalf("module %s lists its MODULE.md metadata as an installed file", m.Name)
			}
		}
	}
}

func TestListVerbosePresetRequirementsMatchDoctor(t *testing.T) {
	res, err := ListVerbose()
	if err != nil {
		t.Fatalf("ListVerbose: %v", err)
	}
	for _, p := range res.Presets {
		switch p.Name {
		case "api-only":
			if p.MinVersions["node"] != "23.6" {
				t.Fatalf("api-only minVersions = %v, want node 23.6", p.MinVersions)
			}
		case "perf-k6":
			if !slices.Contains(p.Requires, "k6") {
				t.Fatalf("perf-k6 requires = %v, want k6", p.Requires)
			}
		}
	}
}
