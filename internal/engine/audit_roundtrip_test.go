package engine

import (
	"testing"

	"github.com/marekbrtkwcz/qakit/assets"
)

// TestInitThenAuditIsCleanForEveryPreset guards the promise that a freshly
// scaffolded repository passes its own `qakit audit`: the ci-pipeline workflow
// runs the audit, so any unwaived skip in a template turns new users' CI red.
// Every preset is initialized with every module it supports.
func TestInitThenAuditIsCleanForEveryPreset(t *testing.T) {
	for _, preset := range assets.AvailablePresets() {
		t.Run(preset, func(t *testing.T) {
			var modules []string
			for _, mod := range assets.AvailableModules() {
				info, err := assets.LoadModuleInfo(mod)
				if err != nil {
					t.Fatalf("module %s: %v", mod, err)
				}
				if info.SupportsPreset(preset) {
					modules = append(modules, mod)
				}
			}

			dir := t.TempDir()
			if _, err := Init(InitOptions{
				Dir:          dir,
				Preset:       preset,
				Adapters:     []string{"claude"},
				Modules:      modules,
				QakitVersion: "1.2.0",
			}); err != nil {
				t.Fatalf("Init(%s, %v): %v", preset, modules, err)
			}

			res, err := Audit(AuditOptions{Dir: dir})
			if err != nil {
				t.Fatalf("Audit: %v", err)
			}
			if !res.Passed {
				for _, f := range res.Findings {
					msg := ""
					if f.Waiver != nil {
						msg = " (" + f.Waiver.Error + ")"
					}
					t.Errorf("%s:%d %s %s: %s%s", f.Path, f.Line, f.Rule, f.Status, f.Snippet, msg)
				}
				t.Fatalf("fresh %s scaffold with modules %v fails its own audit", preset, modules)
			}
		})
	}
}
