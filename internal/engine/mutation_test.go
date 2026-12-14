package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// TestMutationHelperProcess is re-executed as the --command tool by mutation tests.
func TestMutationHelperProcess(t *testing.T) {
	if os.Getenv("QAKIT_MUTATION_HELPER_RUN") != "1" {
		return
	}
	fmt.Println("Mutation score: " + os.Getenv("QAKIT_MUTATION_HELPER_SCORE") + "%")
	os.Exit(0)
}

func mutationTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.7.0",
		Preset:        "vitest",
		Adapters:      []string{"agy"},
		Modules:       []string{"mutation"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestMutationRunParsesScoreAndGates(t *testing.T) {
	dir := mutationTestRepo(t)
	helper := os.Args[0] + " -test.run=TestMutationHelperProcess"
	t.Setenv("QAKIT_MUTATION_HELPER_RUN", "1")
	t.Setenv("QAKIT_MUTATION_HELPER_SCORE", "75.5")

	// Score 75.5% parsed from output; threshold 80 -> fail, 70 -> pass.
	res, err := MutationRun(MutationOptions{Dir: dir, Threshold: 80, Command: helper})
	if err != nil {
		t.Fatal(err)
	}
	if res.Tool != "custom" || res.Score == nil || *res.Score != 75.5 {
		t.Fatalf("score parse: %+v", res)
	}
	if res.Passed {
		t.Fatal("75.5 < 80 must fail")
	}
	res, err = MutationRun(MutationOptions{Dir: dir, Threshold: 70, Command: helper})
	if err != nil || !res.Passed {
		t.Fatalf("75.5 >= 70 must pass: %+v err=%v", res, err)
	}

	// Default tool comes from the preset (vitest -> stryker) — but stryker is
	// not installed here, so the run must fail loudly, not silently pass.
	if _, err := MutationRun(MutationOptions{Dir: dir, Threshold: 80}); err == nil {
		t.Fatal("missing tool binary must be an error")
	}

	// Module not attached -> loud error.
	plain := t.TempDir()
	if err := manifest.Save(plain, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion, QakitVersion: "1.7.0",
		Preset: "vitest", Adapters: []string{"agy"}, Files: map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := MutationRun(MutationOptions{Dir: plain, Command: helper}); err == nil || !strings.Contains(err.Error(), "qakit add mutation") {
		t.Fatalf("missing module must error with the add hint, got %v", err)
	}

	// Stryker JSON report is preferred over output text.
	strykerDir := mutationTestRepo(t)
	repDir := filepath.Join(strykerDir, "reports", "mutation")
	if err := os.MkdirAll(repDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repDir, "mutation.json"), []byte(`{"metrics":{"mutationScore":91.2}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = MutationRun(MutationOptions{Dir: strykerDir, Threshold: 80}) // preset tool = stryker... not installed
	_ = res
	_ = err
	// Tool binary missing: to test JSON parsing without stryker, use custom command that also writes the report.
	res, err = MutationRun(MutationOptions{Dir: strykerDir, Threshold: 80, Command: os.Args[0] + " -test.run=TestMutationHelperProcess"})
	if err != nil {
		t.Fatal(err)
	}
	// tool=custom skips the JSON report lookup; force tool path via preset default is not possible without the binary,
	// so call the extractor directly for the JSON case.
	score, serr := extractMutationScore(strykerDir, "stryker", "ignored output")
	if serr != nil || score != 91.2 {
		t.Fatalf("JSON report score must win: score=%v err=%v", score, serr)
	}
}
