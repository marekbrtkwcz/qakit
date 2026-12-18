package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// initWorkspaceRepo initializes a workspace repository so recursive runs have
// something to aggregate.
func initWorkspaceRepo(t *testing.T, dir string) {
	t.Helper()
	mkdir(t, dir)
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"claude"}}); err != nil {
		t.Fatalf("init workspace %s: %v", dir, err)
	}
}

// editManagedFile appends to a managed file, which every recursive command must
// report as drift.
func editManagedFile(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, ".claude", "agents", "qa-planner.md")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	if _, werr := f.WriteString("\nlocal edit\n"); werr != nil {
		t.Fatalf("edit %s: %v", path, werr)
	}
	if cerr := f.Close(); cerr != nil {
		t.Fatalf("close %s: %v", path, cerr)
	}
}

// workspaceByDir finds the entry for dir: recursive runs report the monorepo
// root itself as a workspace whenever it carries a manifest.
func workspaceByDir[T any](t *testing.T, entries []T, dirOf func(T) string, dir string) T {
	t.Helper()
	for _, e := range entries {
		if dirOf(e) == dir {
			return e
		}
	}
	var zero T
	t.Fatalf("no workspace entry for %s in %d entrie(s)", dir, len(entries))
	return zero
}

func TestStatusRecursiveOutputAndDriftExit(t *testing.T) {
	t.Parallel()
	root := newMonorepoRoot(t, "services/*")
	ws := filepath.Join(root, "services", "api")
	initWorkspaceRepo(t, ws)

	out, _, err := runCLI("status", "--recursive", "--dir", root, "--json")
	if err != nil {
		t.Fatalf("status --recursive --json: %v", err)
	}
	var res engine.RecursiveStatusResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a RecursiveStatusResult: %v\n%s", jerr, out)
	}
	if res.Root != root || len(res.Workspaces) != 2 {
		t.Fatalf("expected root plus one workspace, got %+v", res)
	}
	entry := workspaceByDir(t, res.Workspaces, func(w engine.WorkspaceStatus) string { return w.Dir }, ws)
	if entry.Err != "" || entry.Status.OK == 0 {
		t.Fatalf("expected a clean workspace, got %+v", entry)
	}

	plain, _, err := runCLI("status", "--recursive", "--dir", root)
	if err != nil {
		t.Fatalf("status --recursive: %v", err)
	}
	for _, want := range []string{"qakit status --recursive root=" + root, "== " + ws + " ==", "Summary: "} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain status output is missing %q:\n%s", want, plain)
		}
	}

	editManagedFile(t, ws)
	if _, _, err := runCLI("status", "--recursive", "--dir", root, "--json"); cli.ExitCodeOf(err) != cli.ExitCodeDrift {
		t.Fatalf("drifted workspace: exit code = %d, want %d (err: %v)", cli.ExitCodeOf(err), cli.ExitCodeDrift, err)
	}
}

func TestAuditRecursiveOutputAndWorkspaceError(t *testing.T) {
	t.Parallel()
	root := newMonorepoRoot(t, "services/*")
	ws := filepath.Join(root, "services", "api")
	initWorkspaceRepo(t, ws)

	out, _, err := runCLI("audit", "--recursive", "--dir", root, "--json")
	if err != nil {
		t.Fatalf("audit --recursive --json: %v", err)
	}
	var res engine.RecursiveAuditResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a RecursiveAuditResult: %v\n%s", jerr, out)
	}
	if res.Root != root || len(res.Workspaces) != 2 {
		t.Fatalf("expected root plus one workspace, got %+v", res)
	}
	entry := workspaceByDir(t, res.Workspaces, func(w engine.WorkspaceAudit) string { return w.Dir }, ws)
	if entry.Err != "" || !entry.Audit.Passed {
		t.Fatalf("expected a passing workspace audit, got %+v", entry)
	}

	plain, _, err := runCLI("audit", "--recursive", "--dir", root)
	if err != nil {
		t.Fatalf("audit --recursive: %v", err)
	}
	for _, want := range []string{"qakit audit --recursive root=" + root, "== " + ws + " ==", "scanned=", "Summary: "} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain audit output is missing %q:\n%s", want, plain)
		}
	}

	// A workspace that cannot be audited must surface its error instead of
	// disappearing from the run.
	if werr := os.WriteFile(filepath.Join(ws, manifest.FileName), []byte("{not json"), 0o644); werr != nil {
		t.Fatalf("break workspace manifest: %v", werr)
	}
	broken, _, err := runCLI("audit", "--recursive", "--dir", root)
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeDrift {
		t.Fatalf("broken workspace: exit code = %d, want %d (err: %v)", code, cli.ExitCodeDrift, err)
	}
	if !strings.Contains(broken, "  error: ") {
		t.Errorf("plain audit output must report the workspace error:\n%s", broken)
	}

	brokenJSON, _, _ := runCLI("audit", "--recursive", "--dir", root, "--json")
	var brokenRes engine.RecursiveAuditResult
	if jerr := json.Unmarshal([]byte(brokenJSON), &brokenRes); jerr != nil {
		t.Fatalf("failing workspace must still emit valid JSON: %v\n%s", jerr, brokenJSON)
	}
	if brokenEntry := workspaceByDir(t, brokenRes.Workspaces, func(w engine.WorkspaceAudit) string { return w.Dir }, ws); brokenEntry.Err == "" {
		t.Fatalf("expected the workspace error in JSON, got %+v", brokenRes)
	}
}

// TestRecursiveGateHelper is not a real test: TestVerifyRecursiveOutputAndFailureExit
// re-executes the test binary as a verify gate and reads the outcome from env.
func TestRecursiveGateHelper(t *testing.T) {
	t.Parallel()
	if os.Getenv("QAKIT_CLI_GATE_HELPER") != "1" {
		return
	}
	if os.Getenv("QAKIT_CLI_GATE_FAIL") == "1" {
		os.Exit(1)
	}
	os.Exit(0)
}

// setWorkspaceGate replaces the workspace's verify.gates with the helper gate,
// keeping the test hermetic (no external toolchain is needed).
func setWorkspaceGate(t *testing.T, dir string, failing bool) {
	t.Helper()
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load workspace manifest: %v", err)
	}
	env := []string{"QAKIT_CLI_GATE_HELPER=1"}
	if failing {
		env = append(env, "QAKIT_CLI_GATE_FAIL=1")
	}
	m.Verify = &manifest.VerifyConfig{Gates: []manifest.VerifyGate{{
		Name:    "helper",
		Command: []string{os.Args[0], "-test.run=^TestRecursiveGateHelper$"},
		Env:     env,
	}}}
	if serr := manifest.Save(dir, m); serr != nil {
		t.Fatalf("save workspace manifest: %v", serr)
	}
}

func TestVerifyRecursiveOutputAndFailureExit(t *testing.T) {
	t.Parallel()
	root := newMonorepoRoot(t, "services/*")
	ws := filepath.Join(root, "services", "api")
	initWorkspaceRepo(t, ws)
	setWorkspaceGate(t, ws, false)

	out, _, err := runCLI("verify", "--recursive", "--dir", root, "--json")
	if err != nil {
		t.Fatalf("verify --recursive --json: %v", err)
	}
	var res engine.RecursiveVerifyResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a RecursiveVerifyResult: %v\n%s", jerr, out)
	}
	entry := workspaceByDir(t, res.Workspaces, func(w engine.WorkspaceVerify) string { return w.Dir }, ws)
	if !entry.Verify.Passed || entry.Verify.Failed != 0 || len(entry.Verify.Gates) == 0 {
		t.Fatalf("expected a passing workspace verify, got %+v", entry.Verify)
	}

	plain, _, err := runCLI("verify", "--recursive", "--dir", root)
	if err != nil {
		t.Fatalf("verify --recursive: %v", err)
	}
	for _, want := range []string{"qakit verify --recursive root=" + root, "== " + ws + " ==", "-> passed=true"} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain verify output is missing %q:\n%s", want, plain)
		}
	}

	setWorkspaceGate(t, ws, true)
	failOut, _, err := runCLI("verify", "--recursive", "--dir", root, "--json")
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeVerifyFailed {
		t.Fatalf("failing gate: exit code = %d, want %d (err: %v)", code, cli.ExitCodeVerifyFailed, err)
	}
	var failRes engine.RecursiveVerifyResult
	if jerr := json.Unmarshal([]byte(failOut), &failRes); jerr != nil {
		t.Fatalf("failing gate must still emit valid JSON: %v\n%s", jerr, failOut)
	}
	failEntry := workspaceByDir(t, failRes.Workspaces, func(w engine.WorkspaceVerify) string { return w.Dir }, ws)
	if failEntry.Verify.Passed || failEntry.Verify.Failed == 0 {
		t.Fatalf("expected the failing gate in JSON, got %+v", failEntry.Verify)
	}

	plainFail, _, _ := runCLI("verify", "--recursive", "--dir", root)
	if !strings.Contains(plainFail, "FAIL") {
		t.Errorf("plain verify output must show a failing gate:\n%s", plainFail)
	}
}

// Regression: the root of a monorepo usually carries a preset without code
// gates (ai-overlay ships skills and roles), and that workspace used to fail the
// whole recursive run with "0 failing gate run(s)" and exit 4, while a plain
// `qakit verify` on the same directory exits 0 with a "nothing was verified"
// note.
func TestVerifyRecursiveSkipsWorkspacesWithoutGates(t *testing.T) {
	t.Parallel()
	root := newMonorepoRoot(t, "services/*")
	initWorkspaceRepo(t, filepath.Join(root, "services", "api"))

	out, _, err := runCLI("verify", "--recursive", "--dir", root, "--json")
	if err != nil {
		t.Fatalf("a workspace without gates must not fail the run: %v", err)
	}
	var res engine.RecursiveVerifyResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a RecursiveVerifyResult: %v\n%s", jerr, out)
	}
	entry := workspaceByDir(t, res.Workspaces, func(w engine.WorkspaceVerify) string { return w.Dir }, root)
	if entry.Verify.Passed || entry.Verify.Rounds != 0 || entry.Verify.Note == "" {
		t.Fatalf("a gate-less workspace must stay unchecked but announce why, got %+v", entry.Verify)
	}

	plain, _, _ := runCLI("verify", "--recursive", "--dir", root)
	if !strings.Contains(plain, "-> nothing verified: ") {
		t.Errorf("plain verify output must explain the skipped workspace:\n%s", plain)
	}
}

func TestCheckRecursiveOutputAndDriftExit(t *testing.T) {
	t.Parallel()
	root := newMonorepoRoot(t, "services/*")
	ws := filepath.Join(root, "services", "api")
	initWorkspaceRepo(t, ws)

	// Doctor and audit are unrelated to this contract and the verify stage would
	// spawn real toolchains, so the run keeps status only.
	base := []string{"check", "--recursive", "--dir", root, "--skip-doctor", "--skip-audit", "--skip-verify"}

	out, _, err := runCLI(append(append([]string{}, base...), "--json")...)
	if err != nil {
		t.Fatalf("check --recursive --json: %v", err)
	}
	var res engine.RecursiveCheckResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a RecursiveCheckResult: %v\n%s", jerr, out)
	}
	if res.Root != root || len(res.Workspaces) != 2 || !res.Passed() {
		t.Fatalf("expected root plus one passing workspace, got %+v", res)
	}
	entry := workspaceByDir(t, res.Workspaces, func(w engine.WorkspaceCheck) string { return w.Dir }, ws)
	if len(entry.Check.Stages) == 0 {
		t.Fatalf("expected stage results, got %+v", entry.Check)
	}

	// Both badge styles are exercised: the test buffer is not a terminal, so the
	// default run renders emoji badges and --plain renders ASCII ones.
	plain, _, err := runCLI(append(append([]string{}, base...), "--plain")...)
	if err != nil {
		t.Fatalf("check --recursive --plain: %v", err)
	}
	for _, want := range []string{"qakit check --recursive root=" + root, "== " + ws + " ==", "[PASS]"} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain check output is missing %q:\n%s", want, plain)
		}
	}
	if decorated, _, derr := runCLI(base...); derr != nil || !strings.Contains(decorated, "PASS") {
		t.Errorf("default check output must show a passing stage (err: %v):\n%s", derr, decorated)
	}

	editManagedFile(t, ws)
	drifOut, _, err := runCLI(append(append([]string{}, base...), "--json")...)
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeDrift {
		t.Fatalf("drifted workspace: exit code = %d, want %d (err: %v)", code, cli.ExitCodeDrift, err)
	}
	var driftRes engine.RecursiveCheckResult
	if jerr := json.Unmarshal([]byte(drifOut), &driftRes); jerr != nil {
		t.Fatalf("drift must still emit valid JSON: %v\n%s", jerr, drifOut)
	}
	if driftRes.Passed() {
		t.Fatalf("expected a failing check, got %+v", driftRes)
	}

	plainDrift, _, _ := runCLI(append(append([]string{}, base...), "--plain")...)
	if !strings.Contains(plainDrift, "[FAIL]") {
		t.Errorf("plain check output must show a failing stage:\n%s", plainDrift)
	}
}

func TestDiffRecursiveOutputStaysExitClean(t *testing.T) {
	t.Parallel()
	root := newMonorepoRoot(t, "services/*")
	ws := filepath.Join(root, "services", "api")
	initWorkspaceRepo(t, ws)

	out, _, err := runCLI("diff", "--recursive", "--dir", root, "--json")
	if err != nil {
		t.Fatalf("diff --recursive --json: %v", err)
	}
	var res engine.RecursiveDiffResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a RecursiveDiffResult: %v\n%s", jerr, out)
	}
	if res.Root != root || len(res.Workspaces) != 2 {
		t.Fatalf("expected root plus one workspace, got %+v", res)
	}
	if res.HasDrift() {
		t.Fatalf("a clean monorepo must report no drift: %+v", res)
	}

	plain, _, err := runCLI("diff", "--recursive", "--dir", root)
	if err != nil {
		t.Fatalf("diff --recursive: %v", err)
	}
	for _, want := range []string{"qakit diff --recursive root=" + root, "== " + ws + " ==", "No drift detected"} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain diff output is missing %q:\n%s", want, plain)
		}
	}

	// Drift must not turn the preview into a failure: like the single-repo
	// diff, the entries themselves are the report.
	editManagedFile(t, ws)
	driftJSON, _, err := runCLI("diff", "--recursive", "--dir", root, "--json")
	if err != nil {
		t.Fatalf("a drifted workspace must still exit clean: %v", err)
	}
	var driftRes engine.RecursiveDiffResult
	if jerr := json.Unmarshal([]byte(driftJSON), &driftRes); jerr != nil {
		t.Fatalf("drift must still emit valid JSON: %v\n%s", jerr, driftJSON)
	}
	entry := workspaceByDir(t, driftRes.Workspaces, func(w engine.WorkspaceDiff) string { return w.Dir }, ws)
	if len(entry.Diff.Entries) == 0 || !strings.Contains(entry.Diff.Entries[0].Diff, "-local edit") {
		t.Fatalf("expected the local edit in the unified diff, got %+v", entry.Diff.Entries)
	}

	plainDrift, _, err := runCLI("diff", "--recursive", "--dir", root)
	if err != nil {
		t.Fatalf("a drifted workspace must still exit clean in plain mode: %v", err)
	}
	for _, want := range []string{"# .claude/agents/qa-planner.md (MODIFIED)", "-local edit"} {
		if !strings.Contains(plainDrift, want) {
			t.Errorf("plain diff output is missing %q:\n%s", want, plainDrift)
		}
	}
}

func TestReportRecursiveAggregatesWorkspaceHistory(t *testing.T) {
	t.Parallel()
	root := newMonorepoRoot(t, "services/*")
	ws := filepath.Join(root, "services", "api")
	initWorkspaceRepo(t, ws)
	if err := engine.AppendHistory(ws, engine.HistoryEntry{
		Timestamp:  "2026-12-14T12:00:00Z",
		Command:    "verify",
		Passed:     true,
		Preset:     "ai-overlay",
		FlakyGates: []string{"tests"},
	}); err != nil {
		t.Fatalf("seed workspace history: %v", err)
	}

	out, _, err := runCLI("report", "--recursive", "--dir", root, "--json")
	if err != nil {
		t.Fatalf("report --recursive --json: %v", err)
	}
	var res engine.RecursiveReportResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a RecursiveReportResult: %v\n%s", jerr, out)
	}
	entry := workspaceByDir(t, res.Workspaces, func(w engine.WorkspaceReport) string { return w.Dir }, ws)
	if entry.Err != "" || entry.Report.TotalRuns != 1 || entry.Report.PassedRuns != 1 {
		t.Fatalf("expected the seeded run in the workspace, got %+v", entry)
	}
	if len(entry.Report.TopFlakyGates) != 1 || entry.Report.TopFlakyGates[0].Gate != "tests" {
		t.Fatalf("expected the flaky gate in the trend, got %+v", entry.Report.TopFlakyGates)
	}

	plain, _, err := runCLI("report", "--recursive", "--dir", root)
	if err != nil {
		t.Fatalf("report --recursive: %v", err)
	}
	for _, want := range []string{
		"qakit report --recursive root=" + root,
		"== " + ws + " ==",
		"Runs:       1 shown (of 1 total)",
		"Flaky:      tests (1x)",
		"flaky=tests",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain report output is missing %q:\n%s", want, plain)
		}
	}
	if !strings.Contains(plain, "No local history recorded yet at") {
		t.Errorf("the root without history must be announced, not skipped:\n%s", plain)
	}
}

func runGitCLI(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=qakit-test", "GIT_AUTHOR_EMAIL=qakit-test@example.com",
		"GIT_COMMITTER_NAME=qakit-test", "GIT_COMMITTER_EMAIL=qakit-test@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// `verify --recursive --changed` must be honest on both output channels:
// --json reports skipped workspaces explicitly (skipped + note), and the
// plain report prints a "-> skipped:" line instead of implying a green run.
func TestCLIVerifyRecursiveChangedSkipsUntouchedWorkspaces(t *testing.T) {
	t.Parallel()
	root := newMonorepoRoot(t, "api", "util")
	api := filepath.Join(root, "api")
	util := filepath.Join(root, "util")
	for _, d := range []string{api, util} {
		initWorkspaceRepo(t, d)
	}
	setWorkspaceGate(t, api, false)
	runGitCLI(t, root, "init", "-q", "-b", "main")
	// Track the files before committing so later modifications are visible
	// to git diff (--changed never sees untracked files).
	for path, content := range map[string]string{
		filepath.Join(api, "src.ts"):  "src\n",
		filepath.Join(util, "lib.ts"): "lib\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGitCLI(t, root, "add", ".")
	runGitCLI(t, root, "commit", "-q", "-m", "initial")
	if err := os.WriteFile(filepath.Join(api, "src.ts"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, _, err := runCLI("verify", "--recursive", "--changed", "HEAD", "--rounds", "1", "--dir", root, "--json")
	if err != nil {
		t.Fatalf("verify --recursive --changed --json: %v", err)
	}
	var res engine.RecursiveVerifyResult
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
		t.Fatalf("stdout must hold a RecursiveVerifyResult: %v\n%s", jerr, out)
	}
	if len(res.Workspaces) != 3 {
		t.Fatalf("expected root plus two workspaces, got %+v", res)
	}
	for _, w := range res.Workspaces {
		if w.Dir == api {
			if w.Verify.Skipped || w.Err != "" || len(w.Verify.Gates) == 0 {
				t.Fatalf("api owns the change and must run its gates, got %+v", w)
			}
			continue
		}
		if !w.Verify.Skipped || w.Verify.Note == "" {
			t.Fatalf("%s must be reported as skipped with a note, got %+v", w.Dir, w)
		}
	}

	plain, _, err := runCLI("verify", "--recursive", "--changed", "HEAD", "--rounds", "1", "--dir", root)
	if err != nil {
		t.Fatalf("verify --recursive --changed: %v", err)
	}
	for _, want := range []string{
		"qakit verify --recursive root=" + root,
		"== " + api + " ==",
		"-> skipped: skipped by --since HEAD",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain recursive verify output is missing %q:\n%s", want, plain)
		}
	}
}
