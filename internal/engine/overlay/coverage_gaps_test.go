package overlay

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// CP-08: RemoteHead resolves HEAD of a local file:// repo, and a non-positive
// timeout falls back to DefaultGitTimeout instead of failing immediately.
func TestRemoteHeadLocalRepoAndTimeoutFallback(t *testing.T) {
	repoDir, repoURL := initGitOverlayRepo(t, map[string]string{"skills/x/SKILL.md": "---\nname: x\n---\n"})

	out, err := exec.Command("git", "-C", repoDir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	want := strings.TrimSpace(string(out))

	for _, tc := range []struct {
		name    string
		timeout time.Duration
	}{{"default", DefaultGitTimeout}, {"zero falls back", 0}, {"negative falls back", -time.Second}} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RemoteHead(repoURL, tc.timeout)
			if err != nil {
				t.Fatalf("RemoteHead: %v", err)
			}
			if got != want {
				t.Fatalf("RemoteHead = %q, want %q", got, want)
			}
		})
	}
}

// NB-03: RemoteHead refuses non-git sources and option-like repos/refs before
// invoking git.
func TestRemoteHeadRejectsUnsafeOrNonGitSources(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		wantErr string
	}{
		{name: "local path", source: "./local-dir", wantErr: "not a Git repository source"},
		{name: "empty", source: "", wantErr: "not a Git repository source"},
		{name: "repo starts with dash", source: "--upload-pack=evil.git", wantErr: "refusing unsafe"},
		{name: "ref starts with dash", source: "https://example.com/o.git#--upload-pack=evil", wantErr: "refusing unsafe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := RemoteHead(tt.source, DefaultGitTimeout)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("RemoteHead(%q) error = %v, want substring %q", tt.source, err, tt.wantErr)
			}
		})
	}
}
