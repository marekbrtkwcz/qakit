package verify

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func runGit(t *testing.T, dir string, args ...string) {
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

func TestGatePathMatches(t *testing.T) {
	cases := []struct {
		pattern, file string
		want          bool
	}{
		{"src/", "src/app.ts", true},
		{"src/", "src/deep/nested/app.ts", true},
		{"src/", "tests/app.ts", false},
		{"*.json", "package.json", true},
		{"*.json", "docs/schema.json", false}, // path.Match anchors the whole path
		{"docs/*.md", "docs/README.md", true},
		{"docs/*.md", "docs/deep/README.md", false},
		{"pkg/*.go", "pkg/api.go", true},
	}
	for _, c := range cases {
		if got := gatePathMatches(c.pattern, c.file); got != c.want {
			t.Errorf("gatePathMatches(%q, %q) = %v, want %v", c.pattern, c.file, got, c.want)
		}
	}
}

func TestVerifyShardSelection(t *testing.T) {
	gatesFn := staticGates(
		verifyHelperGate(t, "alpha", "pass"),
		verifyHelperGate(t, "beta", "pass"),
		verifyHelperGate(t, "gamma", "pass"),
	)
	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")
	t.Setenv("QAKIT_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_VERIFY_HELPER", "pass")

	// The union of shards 1..n must be the full list with every gate on
	// exactly one shard, and each result must name what it skipped.
	seen := map[string]bool{}
	for i := 1; i <= 3; i++ {
		res, err := Run(Options{Dir: dir, ShardIndex: i, ShardCount: 3, presetGatesFn: gatesFn})
		if err != nil {
			t.Fatalf("shard %d/3: %v", i, err)
		}
		if res.Shard == "" {
			t.Fatalf("shard %d/3: result must carry the shard label", i)
		}
		if len(res.ConfiguredGates) != 1 {
			t.Fatalf("shard %d/3 must run exactly one gate, got %+v", i, res.ConfiguredGates)
		}
		gate := res.ConfiguredGates[0]
		if seen[gate] {
			t.Fatalf("gate %q ran on more than one shard", gate)
		}
		seen[gate] = true
		if len(res.SkippedGates) != 2 {
			t.Fatalf("shard %d/3 must name the two skipped gates, got %+v", i, res.SkippedGates)
		}
		if !res.Passed {
			t.Fatalf("shard %d/3 must pass with helper gates, got %+v", i, res)
		}
	}
	if len(seen) != 3 {
		t.Fatalf("the union of shards must cover all three gates, got %v", seen)
	}

	for name, opts := range map[string]Options{
		"count below 2": {Dir: dir, ShardIndex: 1, ShardCount: 1, presetGatesFn: gatesFn},
		"index zero":    {Dir: dir, ShardIndex: 0, ShardCount: 2, presetGatesFn: gatesFn},
		"index beyond":  {Dir: dir, ShardIndex: 4, ShardCount: 3, presetGatesFn: gatesFn},
	} {
		if _, err := Run(opts); err == nil {
			t.Errorf("%s: expected an error, got none", name)
		}
	}
}

func TestVerifyChangedSelection(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")

	gate := func(name string, paths []string) manifest.VerifyGate {
		return manifest.VerifyGate{
			Name:    name,
			Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
			Paths:   paths,
		}
	}
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{
				gate("web", []string{"src/", "*.html"}),
				gate("internal", []string{"internal/"}),
				// No paths: the gate is unscoped and must always run.
				gate("always", nil),
			},
		},
		Files: map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	t.Setenv("QAKIT_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_VERIFY_HELPER", "pass")

	// Base commit: nothing changed relative to HEAD yet.
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "app.ts"), []byte("app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "initial")

	// A change under src/ runs the scoped web gate and the unscoped gate,
	// and skips internal with both named in SkippedGates.
	if err := os.WriteFile(filepath.Join(dir, "src", "app.ts"), []byte("app changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Run(Options{Dir: dir, ChangedBase: "HEAD"})
	if err != nil {
		t.Fatalf("changed run: %v", err)
	}
	if !res.Passed {
		t.Fatalf("helper gates must pass, got %+v", res)
	}
	ran := map[string]bool{}
	for _, g := range res.ConfiguredGates {
		ran[g] = true
	}
	if !ran["web"] || !ran["always"] || ran["internal"] {
		t.Fatalf("expected web+always to run and internal to be skipped, got %+v", res.ConfiguredGates)
	}
	if len(res.SkippedGates) != 1 || res.SkippedGates[0] != "internal" {
		t.Fatalf("internal must be the only skipped gate, got %+v", res.SkippedGates)
	}

	// A change no gate is scoped to leaves only the unscoped gate; the run
	// stays honest about it instead of pretending a full suite passed.
	// (The src change is committed first so only the docs change remains.)
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "change src")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = Run(Options{Dir: dir, ChangedBase: "HEAD"})
	if err != nil {
		t.Fatalf("changed run outside all scopes: %v", err)
	}
	if len(res.ConfiguredGates) != 1 || res.ConfiguredGates[0] != "always" {
		t.Fatalf("only the unscoped gate may run, got %+v", res.ConfiguredGates)
	}
	if len(res.SkippedGates) != 2 {
		t.Fatalf("both scoped gates must be named as skipped, got %+v", res.SkippedGates)
	}

	// An unknown revision is an error, never a silent "nothing changed".
	if _, err := Run(Options{Dir: dir, ChangedBase: "no-such-revision"}); err == nil ||
		!strings.Contains(err.Error(), "git diff") {
		t.Fatalf("unknown base must fail with a git error, got %v", err)
	}

	// Outside a git repository the filter cannot resolve anything.
	plain := t.TempDir()
	if err := manifest.Save(plain, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify:        &manifest.VerifyConfig{Gates: []manifest.VerifyGate{gate("always", nil)}},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Dir: plain, ChangedBase: "HEAD"}); err == nil ||
		!strings.Contains(err.Error(), "git ") {
		t.Fatalf("a non-git directory must fail loudly, got %v", err)
	}
}

func TestVerifyChangedSelectionCanEmptyTheList(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "initial")

	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{{
				Name:    "web",
				Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
				Paths:   []string{"src/"},
			}},
		},
		Files: map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}

	// No changed file matches: zero gates run, the run exits with a note (the
	// CLI turns that into exit 0, same as a preset without gates).
	if err := os.WriteFile(filepath.Join(dir, "docs.md"), []byte("more docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Run(Options{Dir: dir, ChangedBase: "HEAD"})
	if err != nil {
		t.Fatalf("changed run with no matching gate: %v", err)
	}
	if res.Passed || res.Rounds != 0 || len(res.Gates) != 0 {
		t.Fatalf("an empty selection must not claim a green run, got %+v", res)
	}
	if len(res.SkippedGates) != 1 || res.SkippedGates[0] != "web" || res.Note == "" {
		t.Fatalf("the skipped gate and a note must explain the empty run, got %+v", res)
	}
}

// A gate with malformed paths entries must fail validation before anything
// runs: globs escaping the repository would silently match nothing.
func TestVerifyRejectsInvalidGatePaths(t *testing.T) {
	dir := t.TempDir()
	for name, paths := range map[string][]string{
		"empty entry":      {""},
		"backslash":        {`src\*.ts`},
		"absolute":         {"/etc"},
		"parent traversal": {"../outside/"},
	} {
		if err := manifest.Save(dir, manifest.Manifest{
			SchemaVersion: manifest.SchemaVersion,
			QakitVersion:  "0.5.0",
			Preset:        "ai-overlay",
			Adapters:      []string{"agy"},
			Verify: &manifest.VerifyConfig{
				Gates: []manifest.VerifyGate{{
					Name:    "bad",
					Command: []string{"true"},
					Paths:   paths,
				}},
			},
			Files: map[string]manifest.FileEntry{},
		}); err != nil {
			t.Fatal(err)
		}
		_, err := Run(Options{Dir: dir})
		if err == nil || !strings.Contains(err.Error(), "paths") {
			t.Errorf("%s: expected a paths validation error, got %v", name, err)
		}
	}
}

func gateNames(gates []GateCommand) []string {
	out := make([]string, 0, len(gates))
	for _, g := range gates {
		out = append(out, g.Name)
	}
	return out
}

func TestApplyTags(t *testing.T) {
	gates := []GateCommand{
		{Name: "lint"}, // untagged infrastructure always runs
		{Name: "tests-smoke", Tags: []string{"smoke"}},
		{Name: "tests-regression", Tags: []string{"regression", "e2e"}},
		{Name: "tests-api", Tags: []string{"API"}}, // matched case-insensitively
	}

	// Empty selection is a no-op.
	kept, skipped, err := applyTags(gates, nil)
	if err != nil || len(kept) != 4 || len(skipped) != 0 {
		t.Fatalf("empty tags must be a no-op, got kept=%v skipped=%v err=%v", gateNames(kept), skipped, err)
	}

	// A single tag keeps untagged gates plus the tagged one; matching is
	// case-insensitive and surrounding whitespace is ignored.
	kept, skipped, err = applyTags(gates, []string{" SMOKE "})
	if err != nil {
		t.Fatalf("applyTags smoke: %v", err)
	}
	if strings.Join(gateNames(kept), ",") != "lint,tests-smoke" || strings.Join(skipped, ",") != "tests-regression,tests-api" {
		t.Fatalf("smoke must keep lint+tests-smoke and skip the rest, got kept=%v skipped=%v", gateNames(kept), skipped)
	}

	// Several tags union their gates.
	kept, skipped, err = applyTags(gates, []string{"smoke", "api"})
	if err != nil {
		t.Fatalf("applyTags smoke,api: %v", err)
	}
	if strings.Join(gateNames(kept), ",") != "lint,tests-smoke,tests-api" || strings.Join(skipped, ",") != "tests-regression" {
		t.Fatalf("smoke+api must keep lint,tests-smoke,tests-api, got kept=%v skipped=%v", gateNames(kept), skipped)
	}

	// A typo must fail loudly and list the available tags.
	_, _, err = applyTags(gates, []string{"smok"})
	if err == nil || !strings.Contains(err.Error(), `unknown tag "smok"`) || !strings.Contains(err.Error(), "smoke") {
		t.Fatalf("unknown tag must be an error listing available tags, got %v", err)
	}

	// A repository with no tagged gates at all must refuse the selection
	// instead of silently running only the untagged gates.
	_, _, err = applyTags([]GateCommand{{Name: "lint"}}, []string{"smoke"})
	if err == nil || !strings.Contains(err.Error(), "no gates are tagged") {
		t.Fatalf("untagged-only repo must refuse --tags, got %v", err)
	}
}

func TestApplyChangedPrioritizesMatchedGatesFirst(t *testing.T) {
	gates := []GateCommand{
		{Name: "global-lint"},
		{Name: "backend-tests", Paths: []string{"api/**"}},
		{Name: "frontend-tests", Paths: []string{"web/**"}},
		{Name: "global-build"},
	}
	kept, skipped := applyChanged(gates, []string{"web/app.tsx"})
	if got := strings.Join(gateNames(kept), ","); got != "frontend-tests,global-lint,global-build" {
		t.Fatalf("expected directly matched gate before unscoped gates, got %q", got)
	}
	if got := strings.Join(skipped, ","); got != "backend-tests" {
		t.Fatalf("expected backend-tests skipped, got %q", got)
	}
}
