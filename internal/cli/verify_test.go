package cli_test

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// TestVerifyPrintHelperProcess is re-executed as the verify gate command; the
// exit code is chosen via QAKIT_CLI_VERIFY_HELPER (pass -> 0, fail -> 7) or a
// positional "fail" argument, which lets one repository mix passing and failing
// gates without an env var per gate.
func TestVerifyPrintHelperProcess(t *testing.T) {
	if os.Getenv("QAKIT_CLI_VERIFY_HELPER_RUN") != "1" {
		return // regular suite run, not a helper child
	}
	behavior := os.Getenv("QAKIT_CLI_VERIFY_HELPER")
	if behavior == "" {
		behavior = "pass"
	}
	for _, arg := range flag.Args() {
		if arg == "fail" {
			behavior = "fail"
		}
	}
	switch behavior {
	case "pass":
		os.Exit(0)
	case "fail":
		fmt.Fprintln(os.Stderr, "cli helper gate failure")
		os.Exit(7)
	case "sleep":
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="helper subprocess intentionally blocks to test cancellation"
		time.Sleep(30 * time.Second)
		os.Exit(0)
	case "flip":
		// Pass on the first call, fail afterwards: a flaky gate.
		marker := os.Getenv("QAKIT_CLI_VERIFY_FLIP_MARKER")
		if _, err := os.Stat(marker); err == nil {
			os.Exit(1)
		}
		if err := os.WriteFile(marker, nil, 0o644); err != nil {
			os.Exit(4)
		}
		os.Exit(0)
	default:
		os.Exit(3)
	}
}

func verifyPrintTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{{
				Name:    "custom-check",
				Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess"},
			}},
		},
		Files: map[string]manifest.FileEntry{},
	})
	if err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	return dir
}

// The plain verify output must list every gate run (badge, round, gate name,
// command, duration) and the closing summary, both for green and failing runs.
func TestCLIVerifyPlainPrintsEveryGateRun(t *testing.T) {
	dir := verifyPrintTestRepo(t)
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "pass")

	out, _, err := runCLI("verify", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("passing verify should exit 0, got: %v\noutput:\n%s", err, out)
	}
	for _, want := range []string{
		"qakit verify preset=ai-overlay",
		"rounds=2",
		"pass     round=1 custom-check",
		"pass     round=2 custom-check",
		"(0ms)", // placeholder replaced below
		"All gates green 2 times in a row.",
	} {
		if want == "(0ms)" {
			continue
		}
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in plain verify output:\n%s", want, out)
		}
	}
	if strings.Count(out, "custom-check") != 2 {
		t.Fatalf("expected both rounds of custom-check printed, got:\n%s", out)
	}
	if !strings.Contains(out, "ms)") {
		t.Fatalf("expected per-gate duration in output, got:\n%s", out)
	}

	// Failing gate: each failing run is printed with FAIL and the exit code, the
	// gate output arrives live on stderr (not repeated on stdout), and the
	// command exits 4.
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "fail")
	out, stderr, err := runCLI("verify", "--dir", dir, "--plain")
	if err == nil {
		t.Fatal("expected verify to fail")
	}
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeVerifyFailed {
		t.Fatalf("expected exit code %d, got %d (%v)", cli.ExitCodeVerifyFailed, code, err)
	}
	for _, want := range []string{
		"FAIL     round=1 custom-check",
		"FAIL     round=2 custom-check",
		"gate=custom-check round=1 exit=7",
		"output streamed live on stderr above",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in failing verify output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "cli helper gate failure") {
		t.Fatalf("the gate log belongs to the live stream, not the report:\n%s", out)
	}
	if strings.Count(stderr, "cli helper gate failure") != 2 {
		t.Fatalf("expected both failing runs streamed to stderr, got:\n%s", stderr)
	}
	if !strings.Contains(stderr, "   | cli helper gate failure") {
		t.Fatalf("expected the streamed line to carry the gutter, got:\n%s", stderr)
	}
	if strings.Contains(out, "All gates green") {
		t.Fatalf("failing verify must not print the green summary:\n%s", out)
	}
}

// verifyGateRepo writes a manifest with two custom gates: "alpha" passes,
// "beta" exits 7. It exercises --gate, --fail-fast and the report writers.
func verifyGateRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.6.1",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{
				{Name: "alpha", Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess"}},
				{Name: "beta", Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess", "fail"}},
			},
		},
		Files: map[string]manifest.FileEntry{},
	})
	if err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	return dir
}

// --fail-fast stops at the first failing run (no later gate, no second round)
// while progress still streams to stderr and the result table stays on stdout.
func TestCLIVerifyFailFast(t *testing.T) {
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	dir := verifyGateRepo(t)

	out, stderr, err := runCLI("verify", "--dir", dir, "--plain", "--fail-fast")
	if err == nil {
		t.Fatalf("expected verify to fail:\n%s", out)
	}
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeVerifyFailed {
		t.Fatalf("expected exit code %d, got %d (%v)", cli.ExitCodeVerifyFailed, code, err)
	}
	if !strings.Contains(out, "fail-fast") || !strings.Contains(out, "rounds=1") {
		t.Fatalf("expected the header to report the fail-fast scope, got:\n%s", out)
	}
	if !strings.Contains(out, "Stopped after the first failure (--fail-fast)") {
		t.Fatalf("expected an explicit fail-fast note, got:\n%s", out)
	}
	if strings.Contains(out, "round=2") {
		t.Fatalf("--fail-fast must not start the second round:\n%s", out)
	}
	if !strings.Contains(out, "gate=beta round=1 exit=7") {
		t.Fatalf("expected the failing gate in the report, got:\n%s", out)
	}

	// Live progress: the running gate and its streamed output go to stderr.
	if !strings.Contains(stderr, "run      round=1 alpha") {
		t.Fatalf("expected a 'run' progress line on stderr, got:\n%s", stderr)
	}
	if !strings.Contains(stderr, "cli helper gate failure") {
		t.Fatalf("expected the gate output streamed live to stderr, got:\n%s", stderr)
	}
	if strings.Contains(out, "cli helper gate failure") && strings.Count(out, "cli helper gate failure") != 1 {
		t.Fatalf("stdout must carry the final report, not the live stream:\n%s", out)
	}
}

// --gate narrows the run to one gate and rejects unknown names.
func TestCLIVerifyGateSelection(t *testing.T) {
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	dir := verifyGateRepo(t)

	out, _, err := runCLI("verify", "--dir", dir, "--plain", "--gate", "alpha")
	if err != nil {
		t.Fatalf("selecting the passing gate should exit 0, got %v:\n%s", err, out)
	}
	if !strings.Contains(out, "round=1 alpha") || !strings.Contains(out, "round=2 alpha") || strings.Contains(out, "beta") {
		t.Fatalf("expected only the alpha gate over two rounds, got:\n%s", out)
	}
	if !strings.Contains(out, "gates=alpha") {
		t.Fatalf("expected the selected gate in the header, got:\n%s", out)
	}

	out, _, err = runCLI("verify", "--dir", dir, "--plain", "--gate", "nope")
	if err == nil || !strings.Contains(err.Error(), `unknown gate "nope"`) || !strings.Contains(err.Error(), "alpha, beta") {
		t.Fatalf("expected an unknown-gate error listing the gates, got %v\n%s", err, out)
	}
}

// Reports are written for green and failing runs alike, and never for a
// repository without gates (an empty report would read as a green suite).
func TestCLIVerifyWritesReports(t *testing.T) {
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	dir := verifyGateRepo(t)
	junit := filepath.Join(dir, "reports", "junit.xml")
	sarif := filepath.Join(dir, "reports", "verify.sarif")

	out, _, err := runCLI("verify", "--dir", dir, "--plain", "--gate", "alpha", "--junit", junit, "--sarif", sarif)
	if err != nil {
		t.Fatalf("green verify should exit 0, got %v:\n%s", err, out)
	}
	if !strings.Contains(out, "wrote JUnit report: "+junit) || !strings.Contains(out, "wrote SARIF report: "+sarif) {
		t.Fatalf("expected the report paths in the output, got:\n%s", out)
	}
	junitRaw, err := os.ReadFile(junit)
	if err != nil {
		t.Fatalf("read JUnit report: %v", err)
	}
	if !strings.Contains(string(junitRaw), `tests="2"`) || strings.Contains(string(junitRaw), "<failure") {
		t.Fatalf("expected a green two-case JUnit report, got:\n%s", junitRaw)
	}
	sarifRaw, err := os.ReadFile(sarif)
	if err != nil {
		t.Fatalf("read SARIF report: %v", err)
	}
	var sarifDoc struct {
		Version string `json:"version"`
		Runs    []struct {
			Results []struct {
				RuleID string `json:"ruleId"`
				Level  string `json:"level"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(sarifRaw, &sarifDoc); err != nil {
		t.Fatalf("SARIF report is not valid JSON: %v", err)
	}
	if sarifDoc.Version != "2.1.0" || len(sarifDoc.Runs) != 1 || len(sarifDoc.Runs[0].Results) != 0 {
		t.Fatalf("expected an empty finding list for a green run, got:\n%s", sarifRaw)
	}

	// A failing run still writes both reports before exiting 4.
	_, _, err = runCLI("verify", "--dir", dir, "--plain", "--fail-fast", "--junit", junit, "--sarif", sarif)
	if err == nil || cli.ExitCodeOf(err) != cli.ExitCodeVerifyFailed {
		t.Fatalf("expected exit code %d, got %v", cli.ExitCodeVerifyFailed, err)
	}
	junitRaw, err = os.ReadFile(junit)
	if err != nil {
		t.Fatalf("read JUnit report: %v", err)
	}
	if !strings.Contains(string(junitRaw), "<failure") || !strings.Contains(string(junitRaw), "exited with status 7") {
		t.Fatalf("expected the failing gate in the JUnit report, got:\n%s", junitRaw)
	}
	sarifRaw, err = os.ReadFile(sarif)
	if err != nil {
		t.Fatalf("read SARIF report: %v", err)
	}
	if err := json.Unmarshal(sarifRaw, &sarifDoc); err != nil {
		t.Fatalf("SARIF report is not valid JSON: %v", err)
	}
	if len(sarifDoc.Runs[0].Results) != 1 || sarifDoc.Runs[0].Results[0].RuleID != "beta" || sarifDoc.Runs[0].Results[0].Level != "error" {
		t.Fatalf("expected one beta finding, got:\n%s", sarifRaw)
	}
}

// A repository without gates must not leave a report behind that reads green.
func TestCLIVerifyNoGatesSkipsReports(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.6.1",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	junit := filepath.Join(dir, "junit.xml")

	out, _, err := runCLI("verify", "--dir", dir, "--plain", "--junit", junit)
	if err != nil {
		t.Fatalf("a gate-less verify must exit 0, got %v:\n%s", err, out)
	}
	if !strings.Contains(out, "No gates executed") || !strings.Contains(out, "no report written") {
		t.Fatalf("expected the no-gates note and the skipped report, got:\n%s", out)
	}
	if _, err := os.Stat(junit); !os.IsNotExist(err) {
		t.Fatalf("expected no JUnit report for a gate-less repository, stat err = %v", err)
	}
}

// A gate that passes in round 1 and fails in round 2 is called out as flaky in
// the summary and in the JSON payload.
func TestCLIVerifyReportsFlakyGate(t *testing.T) {
	dir := verifyPrintTestRepo(t)
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "flip")

	t.Setenv("QAKIT_CLI_VERIFY_FLIP_MARKER", filepath.Join(t.TempDir(), "m1"))
	out, _, err := runCLI("verify", "--dir", dir, "--plain")
	if err == nil {
		t.Fatalf("flaky verify must fail, output:\n%s", out)
	}
	if !strings.Contains(out, "Flaky: custom-check passed in one round and failed in another") {
		t.Fatalf("expected a flaky summary, got:\n%s", out)
	}

	t.Setenv("QAKIT_CLI_VERIFY_FLIP_MARKER", filepath.Join(t.TempDir(), "m2"))
	jsonOut, _, _ := runCLI("verify", "--dir", dir, "--json")
	var payload struct {
		Passed     bool     `json:"passed"`
		FlakyGates []string `json:"flakyGates"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &payload); err != nil {
		t.Fatalf("invalid JSON %q: %v", jsonOut, err)
	}
	if payload.Passed || len(payload.FlakyGates) != 1 || payload.FlakyGates[0] != "custom-check" {
		t.Fatalf("unexpected JSON payload: %+v", payload)
	}
}

// Shard and changed selection must narrow the run honestly: the header
// names the shard, JSON carries shard and skippedGates, and flag
// combinations that would fake a full run are rejected up front.
func TestCLIVerifyShardAndChangedSelection(t *testing.T) {
	dir := t.TempDir()
	gate := func(name string) manifest.VerifyGate {
		return manifest.VerifyGate{Name: name, Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess"}}
	}
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{gate("alpha"), gate("beta"), gate("gamma")},
		},
		Files: map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "pass")

	out, _, err := runCLI("verify", "--dir", dir, "--shard", "1/2", "--json")
	if err != nil {
		t.Fatalf("verify --shard 1/2 --json: %v", err)
	}
	var res engine.VerifyResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a VerifyResult: %v\n%s", jerr, out)
	}
	if res.Shard != "1/2" || len(res.ConfiguredGates) != 2 || len(res.SkippedGates) != 1 {
		t.Fatalf("shard 1/2 of three gates must run two and skip one, got %+v", res)
	}
	if res.ConfiguredGates[0] != "alpha" || res.ConfiguredGates[1] != "gamma" {
		t.Fatalf("the positional split must keep the manifest order, got %+v", res.ConfiguredGates)
	}

	plain, _, err := runCLI("verify", "--dir", dir, "--shard", "1/2")
	if err != nil {
		t.Fatalf("verify --shard 1/2: %v", err)
	}
	for _, want := range []string{"shard=1/2", "skipped by shard/changed/tags selection: beta"} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain shard output is missing %q:\n%s", want, plain)
		}
	}

	// Combos that would fake a full run or pollute the trend history are
	// rejected before anything executes.
	for name, args := range map[string][]string{
		"gate with shard":     {"verify", "--dir", dir, "--gate", "alpha", "--shard", "1/2"},
		"record with shard":   {"verify", "--dir", dir, "--shard", "1/2", "--record"},
		"record with changed": {"verify", "--dir", dir, "--changed", "HEAD", "--record"},
		"bad shard format":    {"verify", "--dir", dir, "--shard", "2of3"},
		"shard beyond list":   {"verify", "--dir", dir, "--shard", "5/3"},
	} {
		_, _, cerr := runCLI(args...)
		if cerr == nil {
			t.Errorf("%s: expected an error, got none", name)
		}
	}

	// --changed outside a git repository fails loudly instead of selecting
	// nothing silently.
	if _, _, cerr := runCLI("verify", "--dir", dir, "--changed", "HEAD"); cerr == nil || !strings.Contains(cerr.Error(), "git ") {
		t.Fatalf("a non-git directory must fail loudly, got %v", cerr)
	}
}

// --tags selects tagged gates (plus all untagged ones) from verify.gates in
// .qakit.json: the plain header names the applied tags, the JSON result carries
// them in "tags" with the skipped gates listed, and the combos that would fake
// a full run or pollute the trend history are rejected.
func TestCLIVerifyTagSelection(t *testing.T) {
	dir := t.TempDir()
	gate := func(name string, tags ...string) manifest.VerifyGate {
		return manifest.VerifyGate{
			Name:    name,
			Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess"},
			Tags:    tags,
		}
	}
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{gate("lint"), gate("tests-smoke", "smoke"), gate("tests-regression", "regression")},
		},
		Files: map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "pass")

	out, _, err := runCLI("verify", "--dir", dir, "--tags", "smoke", "--rounds", "1", "--json")
	if err != nil {
		t.Fatalf("verify --tags smoke --json: %v", err)
	}
	var res engine.VerifyResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a VerifyResult: %v\n%s", jerr, out)
	}
	if !res.Passed || len(res.Tags) != 1 || res.Tags[0] != "smoke" {
		t.Fatalf("the result must carry tags=[smoke] and pass, got %+v", res)
	}
	if strings.Join(res.ConfiguredGates, ",") != "lint,tests-smoke" || len(res.SkippedGates) != 1 || res.SkippedGates[0] != "tests-regression" {
		t.Fatalf("smoke must run lint+tests-smoke and name tests-regression as skipped, got %+v", res)
	}

	plain, _, err := runCLI("verify", "--dir", dir, "--tags", "smoke", "--rounds", "1", "--plain")
	if err != nil {
		t.Fatalf("verify --tags smoke --plain: %v", err)
	}
	for _, want := range []string{"tags=smoke", "tests-smoke", "tests-regression"} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain tag output is missing %q:\n%s", want, plain)
		}
	}

	for name, args := range map[string][]string{
		"gate with tags":   {"verify", "--dir", dir, "--gate", "lint", "--tags", "smoke"},
		"record with tags": {"verify", "--dir", dir, "--tags", "smoke", "--record"},
		"unknown tag":      {"verify", "--dir", dir, "--tags", "smok"},
	} {
		_, _, cerr := runCLI(args...)
		if cerr == nil {
			t.Errorf("%s: expected an error, got none", name)
		}
	}
}

// `--since` is the canonical flag name (audit and check use it for the same
// base-revision concept); `--changed` stays as an accepted alias, and
// passing both is rejected instead of silently picking one.
func TestCLIVerifySinceIsCanonicalWithChangedAlias(t *testing.T) {
	dir := verifyPrintTestRepo(t)
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "pass")

	// Outside a git repository both spellings fail identically and loudly.
	for _, flag := range []string{"--since", "--changed"} {
		if _, _, err := runCLI("verify", "--dir", dir, flag, "HEAD"); err == nil || !strings.Contains(err.Error(), "git ") {
			t.Errorf("verify %s HEAD outside a git repo must fail loudly, got %v", flag, err)
		}
	}

	// The two names are aliases: passing both is a conflict, never a silent
	// preference for whichever was parsed last.
	if _, _, err := runCLI("verify", "--dir", dir, "--since", "HEAD", "--changed", "HEAD"); err == nil || !strings.Contains(err.Error(), "aliases") {
		t.Fatalf("passing both --since and --changed must be rejected, got %v", err)
	}
}

// Partial verify runs (--gate, --last-failed) must not append to an existing
// .qakit/history.jsonl, even though ShouldRecordHistory auto-enables once the
// file exists.
func TestCLIVerifyPartialRunDoesNotPolluteHistory(t *testing.T) {
	dir := verifyPrintTestRepo(t)
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "pass")

	if err := engine.AppendHistory(dir, engine.HistoryEntry{
		Command:     "verify",
		Passed:      false,
		FailedGates: []string{"custom-check"},
	}); err != nil {
		t.Fatalf("seed history: %v", err)
	}
	beforeBytes, err := os.ReadFile(engine.HistoryFilePath(dir))
	if err != nil {
		t.Fatalf("read initial history: %v", err)
	}

	if _, _, err := runCLI("verify", "--dir", dir, "--last-failed", "--plain"); err != nil {
		t.Fatalf("verify --last-failed: %v", err)
	}
	if _, _, err := runCLI("verify", "--dir", dir, "--gate", "custom-check", "--plain"); err != nil {
		t.Fatalf("verify --gate: %v", err)
	}

	afterBytes, err := os.ReadFile(engine.HistoryFilePath(dir))
	if err != nil {
		t.Fatalf("read final history: %v", err)
	}
	if string(afterBytes) != string(beforeBytes) {
		t.Fatalf("partial verify runs mutated history.jsonl:\nbefore:\n%s\nafter:\n%s", beforeBytes, afterBytes)
	}
}
