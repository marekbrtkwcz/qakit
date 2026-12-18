package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// TestWatchHelperProcess is re-executed as the gate command by TestWatch*.
func TestWatchHelperProcess(t *testing.T) {
	if os.Getenv("QAKIT_WATCH_HELPER_RUN") != "1" {
		return
	}
	os.Exit(0)
}

func watchGit(t *testing.T, dir string, args ...string) {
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

func TestSnapshotAndDiff(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("src/a.ts", "a\n")
	write("src/b.ts", "b\n")
	write("node_modules/dep/x.js", "dep\n")
	write(".qakit/history.jsonl", "{}\n")

	s1, err := SnapshotFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(s1) != 2 {
		t.Fatalf("node_modules and .qakit must be skipped, got %v", keys(s1))
	}

	write("src/a.ts", "changed\n")                                       // modified
	write("src/c.ts", "new\n")                                           // added
	if err := os.Remove(filepath.Join(dir, "src", "b.ts")); err != nil { // removed
		t.Fatal(err)
	}
	s2, err := SnapshotFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	diff := DiffSnapshots(s1, s2)
	if strings.Join(diff, ",") != "src/a.ts,src/b.ts,src/c.ts" {
		t.Fatalf("diff must list modified+removed+added sorted, got %v", diff)
	}
	if d := DiffSnapshots(s2, s2); len(d) != 0 {
		t.Fatalf("identical snapshots must diff empty, got %v", d)
	}
}

func keys(m map[string]fileMeta) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestWatchRerunsOnChange(t *testing.T) {
	dir := t.TempDir()
	watchGit(t, dir, "init", "-q", "-b", "main")
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.7.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{Gates: []manifest.VerifyGate{{
			Name:    "tests",
			Command: []string{os.Args[0], "-test.run=TestWatchHelperProcess"},
			Env:     []string{"QAKIT_WATCH_HELPER_RUN=1"},
			Paths:   []string{"src/"},
		}}},
		Files: map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "app.ts"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	watchGit(t, dir, "add", ".")
	watchGit(t, dir, "commit", "-q", "-m", "initial")

	var mu sync.Mutex
	var runs []WatchRun
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	err := Watch(WatchOptions{
		Dir:      dir,
		Base:     "HEAD",
		Interval: 50 * time.Millisecond,
		Debounce: 25 * time.Millisecond,
		MaxRuns:  2,
		Context:  ctx,
		OnRun: func(wr WatchRun) {
			mu.Lock()
			runs = append(runs, wr)
			mu.Unlock()
			if wr.Run == 1 {
				// Modify with a different byte length so change detection does
				// not depend on filesystem mtime granularity.
				if werr := os.WriteFile(filepath.Join(dir, "src", "app.ts"), []byte("v2-changed\n"), 0o644); werr != nil {
					t.Errorf("modify src/app.ts: %v", werr)
				}
			}
		},
	})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(runs) != 2 {
		t.Fatalf("expected 2 runs (initial + after change), got %d", len(runs))
	}
	// A clean tree filters the scoped gate out: nothing runs and the result
	// honestly reports "nothing verified" (Passed=false) with the skip named.
	if len(runs[0].Result.Gates) != 0 || len(runs[0].Result.SkippedGates) != 1 || runs[0].Result.SkippedGates[0] != "tests" {
		t.Fatalf("initial run with a clean tree must skip the scoped gate, got %+v", runs[0].Result)
	}
	if !runs[1].Result.Passed || len(runs[1].Result.Gates) != 1 {
		t.Fatalf("second run must execute the src/-scoped gate, got %+v", runs[1].Result)
	}
	if len(runs[1].Changed) != 1 || runs[1].Changed[0] != "src/app.ts" {
		t.Fatalf("second run must list the changed file, got %v", runs[1].Changed)
	}
}

func TestWatchNonGitDirFailsLoudly(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.7.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	if err := Watch(WatchOptions{Dir: dir, MaxRuns: 1, Interval: 50 * time.Millisecond}); err == nil {
		t.Fatal("watch outside a git repository must fail loudly")
	}
}
