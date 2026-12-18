package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var fixedNow = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)

const oldV = "1.14.2"

// fixtureContents returns realistic content for every versioned file, using
// eol as the line terminator.
func fixtureContents(eol string) map[string]string {
	j := func(lines ...string) string { return strings.Join(lines, eol) + eol }
	return map[string]string{
		".qakit.json":                  j(`{`, `  "schemaVersion": 2,`, `  "qakitVersion": "1.14.2",`, `  "preset": "x"`, `}`),
		"CHANGELOG.md":                 j("# Changelog", "", "## [Unreleased]", "", "## [1.14.2] — 2026-12-18", "", "### Fixed", "- old 1.14.2 entry"),
		"docs/CONTRACTS.md":            j("Released as 1.14.2 earlier.", "```json", `  "qakitVersion": "1.14.2",`, "```", "see v1.14.2"),
		"docs/ROADMAP.md":              j("History: 1.14.2 shipped.", `  "qakitVersion": "1.14.2",`),
		".claude-plugin/plugin.json":   j(`{ "version": "1.14.2" }`),
		".cursor-plugin/plugin.json":   j(`{ "version": "1.14.2" }`),
		"cmd/qakit/winres/winres.json": j(`{ "fixed": "1.14.2.0", "FileVersion": "1.14.2", "ProductVersion": "1.14.2" }`),
	}
}

func writeFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, c := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func readAll(t *testing.T, root string, files map[string]string) map[string]string {
	t.Helper()
	got := map[string]string{}
	for rel := range files {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		got[rel] = string(b)
	}
	return got
}

func assertUnchanged(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, c := range readAll(t, root, files) {
		if c != files[rel] {
			t.Errorf("%s was modified:\n%s", rel, c)
		}
	}
}

func runBump(root string, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(root, args, fixedNow, &out, &errb)
	return code, out.String(), errb.String()
}

func TestRunUpdatesAllFiles(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	root := writeFixture(t, files)
	code, stdout, stderr := runBump(root, "1.15.0")
	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr)
	}
	got := readAll(t, root, files)
	want := map[string]string{
		".qakit.json":                  strings.Replace(files[".qakit.json"], oldV, "1.15.0", 1),
		"CHANGELOG.md":                 strings.Replace(files["CHANGELOG.md"], "## [Unreleased]\n", "## [Unreleased]\n\n## [1.15.0] — 2030-01-02\n", 1),
		"docs/CONTRACTS.md":            strings.Replace(files["docs/CONTRACTS.md"], `"qakitVersion": "1.14.2"`, `"qakitVersion": "1.15.0"`, 1),
		"docs/ROADMAP.md":              strings.Replace(files["docs/ROADMAP.md"], `"qakitVersion": "1.14.2"`, `"qakitVersion": "1.15.0"`, 1),
		".claude-plugin/plugin.json":   strings.Replace(files[".claude-plugin/plugin.json"], oldV, "1.15.0", 1),
		".cursor-plugin/plugin.json":   strings.Replace(files[".cursor-plugin/plugin.json"], oldV, "1.15.0", 1),
		"cmd/qakit/winres/winres.json": `{ "fixed": "1.15.0.0", "FileVersion": "1.15.0", "ProductVersion": "1.15.0" }` + "\n",
	}
	for rel, w := range want {
		if got[rel] != w {
			t.Errorf("%s:\n got: %q\nwant: %q", rel, got[rel], w)
		}
	}
	if !strings.Contains(stdout, "bumped 7 file(s)") {
		t.Errorf("stdout: %s", stdout)
	}
	if strings.Contains(stdout, "release build") || !strings.Contains(stdout, "manually") {
		t.Errorf("syso message should say manual regeneration: %s", stdout)
	}
}

func TestRunDocsOnlyChangeManifestExample(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	root := writeFixture(t, files)
	if code, _, se := runBump(root, "2.0.0"); code != 0 {
		t.Fatalf("exit %d: %s", code, se)
	}
	got := readAll(t, root, files)["docs/CONTRACTS.md"]
	if !strings.Contains(got, "Released as 1.14.2 earlier.") || !strings.Contains(got, "see v1.14.2") {
		t.Errorf("other mentions must stay: %q", got)
	}
	if !strings.Contains(got, `"qakitVersion": "2.0.0"`) {
		t.Errorf("example not bumped: %q", got)
	}
}

func TestRunChangelogHistoryByteIdentical(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	root := writeFixture(t, files)
	if code, _, se := runBump(root, "1.14.3"); code != 0 {
		t.Fatalf("exit %d: %s", code, se)
	}
	got := readAll(t, root, files)["CHANGELOG.md"]
	idx := strings.Index(files["CHANGELOG.md"], "## [1.14.2]")
	if !strings.HasSuffix(got, files["CHANGELOG.md"][idx:]) {
		t.Errorf("history changed: %q", got)
	}
	if !strings.HasPrefix(got, "# Changelog\n\n## [Unreleased]\n\n## [1.14.3] — 2030-01-02\n") {
		t.Errorf("heading missing: %q", got)
	}
}

func TestRunDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	root := writeFixture(t, files)
	for _, args := range [][]string{{"--dry-run", "1.15.0"}, {"1.15.0", "--dry-run"}, {"v1.15.0", "-dry-run"}} {
		code, stdout, stderr := runBump(root, args...)
		if code != 0 {
			t.Fatalf("%v: exit %d, stderr: %s", args, code, stderr)
		}
		if !strings.Contains(stdout, "dry-run: no files written") {
			t.Errorf("%v: stdout: %s", args, stdout)
		}
		assertUnchanged(t, root, files)
	}
}

func TestRunFlagAfterAndBeforeVersion(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	root := writeFixture(t, files)
	code, _, stderr := runBump(root, "v1.14.0", "--dry-run")
	if code != 0 {
		t.Fatalf("documented call failed: exit %d, stderr: %s", code, stderr)
	}
}

func TestRunVPrefix(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	root := writeFixture(t, files)
	if code, _, se := runBump(root, "v1.15.0"); code != 0 {
		t.Fatalf("exit %d: %s", code, se)
	}
	if got := readAll(t, root, files)[".qakit.json"]; !strings.Contains(got, `"qakitVersion": "1.15.0"`) {
		t.Errorf("got %q", got)
	}
}

func TestRunUsageErrors(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	root := writeFixture(t, files)
	cases := [][]string{
		{},
		{"1.2.3", "1.2.4"},
		{"1.2"},
		{"1.2.3.4"},
		{"abc"},
		{"1.2.3-rc1"},
		{"--nope", "1.2.3"},
	}
	for _, args := range cases {
		if code, _, _ := runBump(root, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
	assertUnchanged(t, root, files)
}

func TestRunHelp(t *testing.T) {
	t.Parallel()
	root := writeFixture(t, fixtureContents("\n"))
	if code, _, _ := runBump(root, "-h"); code != 0 {
		t.Errorf("exit %d, want 0", code)
	}
}

func TestRunSameVersionNoop(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	root := writeFixture(t, files)
	code, stdout, _ := runBump(root, "v"+oldV)
	if code != 0 || !strings.Contains(stdout, "already at") {
		t.Errorf("exit %d stdout %q", code, stdout)
	}
	assertUnchanged(t, root, files)
}

func TestRunPreservesCRLF(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\r\n")
	root := writeFixture(t, files)
	if code, _, se := runBump(root, "1.15.0"); code != 0 {
		t.Fatalf("exit %d: %s", code, se)
	}
	for rel, c := range readAll(t, root, files) {
		if strings.Contains(strings.ReplaceAll(c, "\r\n", ""), "\n") || strings.Contains(strings.ReplaceAll(c, "\r\n", ""), "\r") {
			t.Errorf("%s has non-CRLF line endings: %q", rel, c)
		}
	}
	cl := readAll(t, root, files)["CHANGELOG.md"]
	if !strings.Contains(cl, "## [Unreleased]\r\n\r\n## [1.15.0] — 2030-01-02\r\n\r\n## [1.14.2]") {
		t.Errorf("changelog: %q", cl)
	}
}

func TestRunMissingUnreleasedIsError(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	files["CHANGELOG.md"] = "# Changelog\n\n## [1.14.2] — x\n"
	root := writeFixture(t, files)
	code, _, stderr := runBump(root, "1.15.0")
	if code == 0 || !strings.Contains(stderr, "Unreleased") {
		t.Errorf("exit %d stderr %q", code, stderr)
	}
	assertUnchanged(t, root, files)
}

func TestRunMissingFile(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	delete(files, "docs/ROADMAP.md")
	root := writeFixture(t, files)
	code, _, stderr := runBump(root, "1.15.0")
	if code != 1 || !strings.Contains(stderr, "docs/ROADMAP.md") {
		t.Errorf("exit %d stderr %q", code, stderr)
	}
	assertUnchanged(t, root, files)
}

func TestRunInvalidManifest(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{
		"bad json":    "{not json",
		"bad version": `{"qakitVersion": "nightly"}`,
		"empty":       `{}`,
	} {
		files := fixtureContents("\n")
		files[".qakit.json"] = content
		root := writeFixture(t, files)
		if code, _, _ := runBump(root, "1.15.0"); code != 1 {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
		assertUnchanged(t, root, files)
	}
	root := t.TempDir()
	if code, _, _ := runBump(root, "1.15.0"); code != 1 {
		t.Errorf("missing manifest: exit %d, want 1", code)
	}
}

// Defect: a file lacking the current version must be an error, writing nothing.
func TestRunFileWithoutVersionIsErrorAndWritesNothing(t *testing.T) {
	t.Parallel()
	for _, rel := range []string{".cursor-plugin/plugin.json", "docs/CONTRACTS.md"} {
		files := fixtureContents("\n")
		files[rel] = "nothing relevant here\n"
		root := writeFixture(t, files)
		code, _, stderr := runBump(root, "1.15.0")
		if code == 0 || !strings.Contains(stderr, rel) {
			t.Errorf("%s: exit %d stderr %q", rel, code, stderr)
		}
		assertUnchanged(t, root, files)
	}
}

// Defect: a failure on a later file must not leave earlier files bumped.
func TestRunNoPartialWrites(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	delete(files, "cmd/qakit/winres/winres.json")
	root := writeFixture(t, files)
	if code, _, _ := runBump(root, "1.15.0"); code == 0 {
		t.Fatal("expected failure")
	}
	assertUnchanged(t, root, files)
}

func TestRunWriteFailureReported(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	root := writeFixture(t, files)
	p := filepath.Join(root, ".claude-plugin", "plugin.json")
	if err := os.Chmod(p, 0o444); err != nil {
		t.Skip(err)
	}
	if f, err := os.OpenFile(p, os.O_WRONLY, 0); err == nil {
		_ = f.Close()
		t.Skip("read-only attribute not enforced")
	}
	code, _, stderr := runBump(root, "1.15.0")
	if code != 1 || !strings.Contains(stderr, "write") {
		t.Errorf("exit %d stderr %q", code, stderr)
	}
}

// Defect: whole-token replacement, single pass.
func TestReplaceVersionTokens(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, in, oldV, newV, want string
		n                          int
	}{
		{"simple", `"1.1.1"`, "1.1.1", "2.2.2", `"2.2.2"`, 1},
		{"four-part", `"1.1.1.0" "1.1.1"`, "1.1.1", "2.2.2", `"2.2.2.0" "2.2.2"`, 2},
		{"longer major", "11.1.1", "1.1.1", "2.2.2", "11.1.1", 0},
		{"longer patch", "1.1.10", "1.1.1", "2.2.2", "1.1.10", 0},
		{"longer prefix part", "0.1.1.1", "1.1.1", "2.2.2", "0.1.1.1", 0},
		{"longer suffix part", "1.1.1.5", "1.1.1", "2.2.2", "1.1.1.5", 0},
		{"X.Y.Z.0 then digit", "1.1.1.05", "1.1.1", "2.2.2", "1.1.1.05", 0},
		{"no re-replace", "1.1.1", "1.1.1", "11.1.1", "11.1.1", 1},
		{"no re-replace four-part", "1.1.1.0 1.1.1", "1.1.1", "1.1.10", "1.1.10.0 1.1.10", 2},
		{"v prefix", "v1.1.1", "1.1.1", "2.2.2", "v2.2.2", 1},
		{"sentence period", "since 1.1.1. Done", "1.1.1", "2.2.2", "since 2.2.2. Done", 1},
		{"mixed", "11.1.1 1.1.1 1.1.10", "1.1.1", "2.2.2", "11.1.1 2.2.2 1.1.10", 1},
		{"at start and end", "1.1.1", "1.1.1", "2.2.2", "2.2.2", 1},
	}
	for _, c := range cases {
		got, n := replaceVersionTokens(c.in, c.oldV, c.newV)
		if got != c.want || n != c.n {
			t.Errorf("%s: got (%q, %d), want (%q, %d)", c.name, got, n, c.want, c.n)
		}
	}
}

func TestRunDoesNotCorruptLongerVersions(t *testing.T) {
	t.Parallel()
	files := fixtureContents("\n")
	files[".claude-plugin/plugin.json"] = `{ "version": "1.14.2", "dep": "11.14.2", "other": "1.14.20" }` + "\n"
	root := writeFixture(t, files)
	if code, _, se := runBump(root, "1.14.3"); code != 0 {
		t.Fatalf("exit %d: %s", code, se)
	}
	want := `{ "version": "1.14.3", "dep": "11.14.2", "other": "1.14.20" }` + "\n"
	if got := readAll(t, root, files)[".claude-plugin/plugin.json"]; got != want {
		t.Errorf("got %q", got)
	}
}

func TestCurrentVersionStripsV(t *testing.T) {
	t.Parallel()
	// A leading "v" in the manifest is tolerated and stripped.
	root := writeFixture(t, map[string]string{".qakit.json": `{"qakitVersion": "v3.4.5"}`})
	v, err := currentVersion(root)
	if err != nil || v != "3.4.5" {
		t.Errorf("got %q, %v", v, err)
	}
}
