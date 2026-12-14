package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestCheckCLIUnifiedJSONSARIFAndGitHubSummary(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}

	sarifPath := filepath.Join(t.TempDir(), "check.sarif")
	summaryPath := filepath.Join(t.TempDir(), "step-summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", summaryPath)

	var out bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{
		"check", "--dir", dir,
		"--skip-doctor", "--skip-verify",
		"--sarif", sarifPath,
		"--github-summary",
		"--json",
	})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("qakit check failed: %v", err)
	}

	var payload engine.CheckResult
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal check JSON: %v", err)
	}
	if !payload.Passed || payload.ExitCode != 0 {
		t.Fatalf("expected clean check result, got %+v", payload)
	}

	if _, err := os.Stat(sarifPath); err != nil {
		t.Fatalf("expected combined SARIF file written: %v", err)
	}
	summaryData, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatalf("read GITHUB_STEP_SUMMARY: %v", err)
	}
	if !strings.Contains(string(summaryData), "## qakit check — PASS") {
		t.Fatalf("unexpected GITHUB_STEP_SUMMARY:\n%s", string(summaryData))
	}
}

// `check --since` now scopes two stages: the audit and the verify selection.
// A clean tree with only scoped gates must skip the verify stage explicitly
// (never claim a green run), while --junit and --shard flow to the verify
// stage like their `qakit verify` counterparts.
func TestCheckCLISinceScopesVerifyAndNewFlagsFlow(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.Verify = &manifest.VerifyConfig{Gates: []manifest.VerifyGate{
		{Name: "web", Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess"}, Paths: []string{"src/"}},
		{Name: "lib", Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess"}, Paths: []string{"internal/"}},
	}}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "pass")

	runGitCLI(t, dir, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "app.ts"), []byte("app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCLI(t, dir, "add", ".")
	runGitCLI(t, dir, "commit", "-q", "-m", "initial")

	// Clean tree, every gate scoped: the verify stage is skipped with the
	// selection note and the whole check still passes.
	out, _, err := runCLI("check", "--dir", dir, "--since", "HEAD", "--skip-doctor", "--skip-audit", "--json")
	if err != nil {
		t.Fatalf("check --since with a clean tree must pass, got %v\n%s", err, out)
	}
	var res engine.CheckResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a CheckResult: %v\n%s", jerr, out)
	}
	if !res.Passed || res.Verify == nil || len(res.Verify.Gates) != 0 {
		t.Fatalf("a clean tree must run no scoped gate, got %+v", res)
	}
	for _, st := range res.Stages {
		if st.Name == "verify" && st.Status != "skip" {
			t.Fatalf("the verify stage must be reported as skip, got %+v", st)
		}
	}

	// A change under src/ wakes only the web gate; the JUnit report reflects
	// exactly what ran.
	if err := os.WriteFile(filepath.Join(dir, "src", "app.ts"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	junitPath := filepath.Join(t.TempDir(), "check-junit.xml")
	out, _, err = runCLI("check", "--dir", dir, "--since", "HEAD", "--skip-doctor", "--skip-audit", "--junit", junitPath, "--json")
	if err != nil {
		t.Fatalf("check --since --junit: %v\n%s", err, out)
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	if res.Verify == nil || len(res.Verify.ConfiguredGates) != 1 || res.Verify.ConfiguredGates[0] != "web" {
		t.Fatalf("only the web gate may run after an src/ change, got %+v", res.Verify)
	}
	junit, rerr := os.ReadFile(junitPath)
	if rerr != nil {
		t.Fatalf("the JUnit report must be written: %v", rerr)
	}
	if !strings.Contains(string(junit), "testsuite") || !strings.Contains(string(junit), "web") || strings.Contains(string(junit), "internal") {
		t.Fatalf("the JUnit report must cover exactly the web gate:\n%s", junit)
	}

	// --shard narrows the verify stage exactly like `qakit verify`.
	out, _, err = runCLI("check", "--dir", dir, "--skip-doctor", "--skip-audit", "--skip-status", "--shard", "1/2", "--json")
	if err != nil {
		t.Fatalf("check --shard 1/2: %v\n%s", err, out)
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	if res.Verify == nil || len(res.Verify.ConfiguredGates) != 1 || res.Verify.ConfiguredGates[0] != "web" || res.Verify.Shard != "1/2" {
		t.Fatalf("shard 1/2 of two gates must run the first one, got %+v", res.Verify)
	}

	// The selection rules match `qakit verify`: an explicit gate list already
	// narrows the run, and a partial run must not enter the trends.
	for name, args := range map[string][]string{
		"gate with since":   {"check", "--dir", dir, "--gate", "web", "--since", "HEAD"},
		"gate with shard":   {"check", "--dir", dir, "--gate", "web", "--shard", "1/2"},
		"record with since": {"check", "--dir", dir, "--since", "HEAD", "--record"},
	} {
		if _, _, cerr := runCLI(args...); cerr == nil {
			t.Errorf("%s: expected an error, got none", name)
		}
	}
}

// `check --tags` narrows the verify stage exactly like `qakit verify --tags`,
// and --record refuses to combine with any selection flag (a partial verify
// run must not enter the trend history).
func TestCheckCLITagsNarrowVerifyStage(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	helper := func(name string, tags ...string) manifest.VerifyGate {
		return manifest.VerifyGate{
			Name:    name,
			Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess"},
			Tags:    tags,
		}
	}
	m.Verify = &manifest.VerifyConfig{Gates: []manifest.VerifyGate{
		helper("lint"),
		helper("tests-smoke", "smoke"),
		helper("tests-regression", "regression"),
	}}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "pass")

	out, _, err := runCLI("check", "--dir", dir, "--tags", "smoke", "--skip-doctor", "--skip-audit", "--skip-status", "--json")
	if err != nil {
		t.Fatalf("check --tags smoke: %v\n%s", err, out)
	}
	var res engine.CheckResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("unmarshal: %v\n%s", jerr, out)
	}
	if res.Verify == nil {
		t.Fatal("verify stage must have run")
	}
	if strings.Join(res.Verify.ConfiguredGates, ",") != "lint,tests-smoke" ||
		len(res.Verify.SkippedGates) != 1 || res.Verify.SkippedGates[0] != "tests-regression" {
		t.Fatalf("verify stage must run lint+tests-smoke and skip tests-regression, got %+v", res.Verify)
	}
	if len(res.Verify.Tags) != 1 || res.Verify.Tags[0] != "smoke" {
		t.Fatalf("verify result must carry tags=[smoke], got %v", res.Verify.Tags)
	}

	// Selection combos that would fake a full run or pollute history.
	for name, args := range map[string][]string{
		"gate with tags":    {"check", "--dir", dir, "--gate", "lint", "--tags", "smoke"},
		"record with tags":  {"check", "--dir", dir, "--tags", "smoke", "--record"},
		"record with gate":  {"check", "--dir", dir, "--gate", "lint", "--record"},
		"record with shard": {"check", "--dir", dir, "--shard", "1/2", "--record"},
		"unknown tag":       {"check", "--dir", dir, "--tags", "smok"},
	} {
		if _, _, cerr := runCLI(args...); cerr == nil {
			t.Errorf("%s: expected an error, got none", name)
		}
	}
}
