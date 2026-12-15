package doctor_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// The contract/mutation/report probes (pact, stryker, mutmut, gremlins,
// allure) are known tools with install hints, optional by default.
func TestRunContractAndMutationToolProbes(t *testing.T) {
	lookup := func(bin string) (string, error) {
		return "", errors.New("missing")
	}

	results, err := doctor.Run([]string{"pact", "stryker", "mutmut", "gremlins", "allure"}, "linux", lookup)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(results) != 5 {
		t.Fatalf("expected 5 results, got %d", len(results))
	}
	for _, r := range results {
		if r.Found {
			t.Errorf("%s should be reported missing with the fake lookup", r.Tool.Name)
		}
		if !r.Tool.Optional {
			t.Errorf("%s must stay optional without a requiring preset/module", r.Tool.Name)
		}
		if r.InstallHint == "" {
			t.Errorf("%s needs a linux install hint", r.Tool.Name)
		}
	}

	// Unknown-tool errors must mention the new probes.
	_, err = doctor.Run([]string{"nope"}, "linux", lookup)
	if err == nil || !strings.Contains(err.Error(), "stryker") || !strings.Contains(err.Error(), "allure") {
		t.Fatalf("unknown-tool error should list the new probes, got: %v", err)
	}
}

// The pact preset requires the pact CLI; the mutation module requires the
// runner matching the preset (stryker for vitest).
func TestRunForDirRequiresPactCLIForPactPreset(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.7.0",
		Preset:        "pact",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}

	lookup := func(bin string) (string, error) { return "", errors.New("missing") }
	results, _, err := doctor.RunForDir([]string{"node", "pact"}, dir, "linux", lookup)
	if err != nil {
		t.Fatalf("RunForDir failed: %v", err)
	}
	byName := map[string]doctor.CheckResult{}
	for _, r := range results {
		byName[r.Tool.Name] = r
	}
	if byName["pact"].Tool.Optional {
		t.Error("expected pact CLI to be required for the pact preset")
	}
	if byName["node"].Tool.Optional {
		t.Error("expected node to be required for the pact preset")
	}
}

func TestRunForDirRequiresMutationRunnerPerPreset(t *testing.T) {
	cases := []struct {
		preset string
		tool   string
	}{
		{"vitest", "stryker"},
		{"web-e2e", "stryker"},
		{"python-pytest", "mutmut"},
		{"go-api", "gremlins"},
	}
	for _, tc := range cases {
		dir := t.TempDir()
		if err := manifest.Save(dir, manifest.Manifest{
			SchemaVersion: manifest.SchemaVersion,
			QakitVersion:  "1.7.0",
			Preset:        tc.preset,
			Modules:       []string{"mutation"},
			Adapters:      []string{"agy"},
			Files:         map[string]manifest.FileEntry{},
		}); err != nil {
			t.Fatal(err)
		}

		lookup := func(bin string) (string, error) { return "", errors.New("missing") }
		results, _, err := doctor.RunForDir([]string{tc.tool}, dir, "linux", lookup)
		if err != nil {
			t.Fatalf("RunForDir(%s) failed: %v", tc.preset, err)
		}
		if len(results) != 1 || results[0].Tool.Name != tc.tool || results[0].Tool.Optional {
			t.Errorf("preset %s: expected %s to be required, got %+v", tc.preset, tc.tool, results)
		}
	}
}

// RequiredToolsForPreset is the single source of truth (also shown by
// list --verbose and explain <preset>).
func TestRequiredToolsForPresetPact(t *testing.T) {
	tools, _ := doctor.RequiredToolsForPreset("pact")
	joined := strings.Join(tools, ",")
	if !strings.Contains(joined, "pact") || !strings.Contains(joined, "node") {
		t.Fatalf("pact preset should require node and pact, got %v", tools)
	}
}

// The mobile-e2e device probes (maestro, appium, adb) are known optional
// tools with install hints; only maestro is promoted to required by the
// preset, the device-farm tools stay optional.
func TestRunMobileDeviceToolProbes(t *testing.T) {
	lookup := func(bin string) (string, error) {
		return "", errors.New("missing")
	}

	results, err := doctor.Run([]string{"maestro", "appium", "adb"}, "linux", lookup)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	for _, r := range results {
		if r.Found {
			t.Errorf("%s should be reported missing with the fake lookup", r.Tool.Name)
		}
		if !r.Tool.Optional {
			t.Errorf("%s must stay optional without a requiring preset/module", r.Tool.Name)
		}
		if r.InstallHint == "" {
			t.Errorf("%s needs a linux install hint", r.Tool.Name)
		}
	}

	_, err = doctor.Run([]string{"nope"}, "linux", lookup)
	if err == nil || !strings.Contains(err.Error(), "adb") || !strings.Contains(err.Error(), "appium") {
		t.Fatalf("unknown-tool error should list the mobile device probes, got: %v", err)
	}
}
