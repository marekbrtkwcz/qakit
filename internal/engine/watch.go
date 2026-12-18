package engine

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/engine/verify"
)

// watchSkipDirs are never snapshotted: VCS/dependency/build dirs plus .qakit
// itself, whose history/lock writes must never retrigger a run.
var watchSkipDirs = func() map[string]bool {
	m := map[string]bool{".qakit": true, ".idea": true, ".vscode": true}
	for k, v := range traceSkipDirs {
		m[k] = v
	}
	return m
}()

// WatchOptions configures the watch loop (`qakit watch`).
type WatchOptions struct {
	Dir string
	// Base is the git revision changes are measured against (default "HEAD").
	// The verify stage runs with ChangedBase=Base, so only gates whose "paths"
	// globs match changed files run — the same selection as `verify --since`.
	Base string
	// Interval is the polling period (default 1s). Polling keeps qakit
	// zero-dependency: no fsnotify watcher, works on every filesystem.
	Interval time.Duration
	// Debounce is the quiet window after the first detected change before a
	// run starts (default 300ms), so a multi-file save triggers one run.
	Debounce time.Duration
	// Rounds, Gates, Tags, Timeout narrow the verify runs like the
	// equivalent `qakit verify` flags. Rounds defaults to 1 in watch mode.
	Rounds  int
	Gates   []string
	Tags    []string
	Timeout time.Duration
	// MaxRuns stops the loop after N runs (0 = run until Context is
	// cancelled). Useful for tests and CI smoke (`--max-runs 1` = run once).
	MaxRuns int
	Context context.Context
	Hooks   VerifyHooks
	// OnRun fires after every completed verify run with the changed files.
	OnRun func(WatchRun)
}

// WatchRun records one watch iteration.
type WatchRun struct {
	Run     int          `json:"run"`
	Changed []string     `json:"changed,omitempty"`
	Result  VerifyResult `json:"result"`
}

type fileMeta struct {
	modUnixNano int64
	size        int64
}

// SnapshotFiles records mtime+size of every non-skipped file under dir.
func SnapshotFiles(dir string) (map[string]fileMeta, error) {
	out := map[string]fileMeta{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != dir && watchSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return nil
		}
		info, serr := d.Info()
		if serr != nil {
			return nil
		}
		out[filepath.ToSlash(rel)] = fileMeta{modUnixNano: info.ModTime().UnixNano(), size: info.Size()}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// DiffSnapshots returns the sorted relative paths that were added, modified,
// or removed between two snapshots.
func DiffSnapshots(oldSnap, newSnap map[string]fileMeta) []string {
	var out []string
	for rel, n := range newSnap {
		o, ok := oldSnap[rel]
		if !ok || o != n {
			out = append(out, rel)
		}
	}
	for rel := range oldSnap {
		if _, ok := newSnap[rel]; !ok {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

// Watch runs the verify stage once, then re-runs it whenever files under dir
// change relative to Base. It polls (no external watcher dependency), debounces
// bursts of saves into one run, and stops when Context is cancelled or MaxRuns
// is reached. A non-git directory or unknown base revision is a loud error.
func Watch(opts WatchOptions) error {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = "."
	}
	base := strings.TrimSpace(opts.Base)
	if base == "" {
		base = "HEAD"
	}
	interval := opts.Interval
	if interval <= 0 {
		interval = time.Second
	}
	debounce := opts.Debounce
	if debounce <= 0 {
		debounce = 300 * time.Millisecond
	}
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	rounds := opts.Rounds
	if rounds == 0 {
		rounds = 1
	}

	// Fail loudly before the first run when the base is unusable.
	if _, err := verify.ChangedFilesIn(dir, base); err != nil {
		return err
	}

	runOnce := func(n int) (WatchRun, error) {
		changed, err := verify.ChangedFilesIn(dir, base)
		if err != nil {
			return WatchRun{}, err
		}
		vr, err := Verify(VerifyOptions{
			Dir:         dir,
			ChangedBase: base,
			Gates:       opts.Gates,
			Tags:        opts.Tags,
			Rounds:      rounds,
			Timeout:     opts.Timeout,
			Context:     ctx,
			Hooks:       opts.Hooks,
		})
		if err != nil {
			return WatchRun{}, err
		}
		wr := WatchRun{Run: n, Changed: changed, Result: vr}
		if opts.OnRun != nil {
			opts.OnRun(wr)
		}
		return wr, nil
	}

	// Capture the baseline snapshot before the initial run so edits made while
	// run 1 is executing are never silently dropped.
	snap, err := SnapshotFiles(dir)
	if err != nil {
		return fmt.Errorf("snapshot %s: %w", dir, err)
	}

	runs := 0
	if _, err := runOnce(1); err != nil {
		return err
	}
	runs++
	if opts.MaxRuns > 0 && runs >= opts.MaxRuns {
		return nil
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		newSnap, err := SnapshotFiles(dir)
		if err != nil {
			return fmt.Errorf("snapshot %s: %w", dir, err)
		}
		diff := DiffSnapshots(snap, newSnap)
		if len(diff) == 0 {
			continue
		}
		// Debounce: wait for a quiet window, folding in further changes.
		quiet := time.NewTimer(debounce)
	debounce:
		for {
			select {
			case <-ctx.Done():
				quiet.Stop()
				return nil
			case <-quiet.C:
				break debounce
			case <-time.After(interval):
				merged, err := SnapshotFiles(dir)
				if err != nil {
					quiet.Stop()
					return fmt.Errorf("snapshot %s: %w", dir, err)
				}
				if d := DiffSnapshots(newSnap, merged); len(d) > 0 {
					newSnap = merged
					quiet.Reset(debounce)
				}
			}
		}
		snap = newSnap
		if _, err := runOnce(runs + 1); err != nil {
			return err
		}
		runs++
		if opts.MaxRuns > 0 && runs >= opts.MaxRuns {
			return nil
		}
	}
}
