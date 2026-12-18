package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/toolradar"
)

func TestRadarCLIProjectMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{
		"devDependencies": {
			"@playwright/test": "^1.66.0",
			"tsx": "^4.23.16"
		}
	}`), 0o644); err != nil {
		t.Fatalf("write package.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".qakit.json"), []byte(`{
		"preset": "perf-k6",
		"modules": []
	}`), 0o644); err != nil {
		t.Fatalf("write .qakit.json: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.RawPath, "@playwright") || strings.Contains(r.URL.Path, "@playwright"):
			_, _ = w.Write([]byte(`{"version":"1.67.0"}`))
		case strings.HasSuffix(r.URL.Path, "/tsx/latest"):
			_, _ = w.Write([]byte(`{"version":"4.23.16"}`))
		case r.URL.Path == "/repos/grafana/k6/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v2.4.0","html_url":"https://github.com/grafana/k6/releases/tag/v2.4.0","published_at":"2026-11-12T10:00:00Z","body":"Faster TS execution."}`))
		case r.URL.Path == "/repos/microsoft/playwright/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v1.67.0","html_url":"https://github.com/microsoft/playwright/releases/tag/v1.67.0","published_at":"2026-12-01T10:00:00Z","body":"New trace viewer improvements."}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	origFactory := newRadarClient
	newRadarClient = func(timeout time.Duration, token string, fetchNotes bool) *toolradar.Client {
		return &toolradar.Client{
			HTTPClient:    srv.Client(),
			NPMBaseURL:    srv.URL,
			PyPIBaseURL:   srv.URL,
			GitHubBaseURL: srv.URL,
			Concurrency:   2,
			FetchNotes:    fetchNotes,
		}
	}
	t.Cleanup(func() { newRadarClient = origFactory })

	// 1. Default terminal table with --outdated-only --notes (emoji mode via in-memory buffer)
	t.Setenv("NO_COLOR", "")
	var out bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"radar", "--dir", dir, "--outdated-only", "--notes"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("radar failed: %v\n%s", err, out.String())
	}
	got := out.String()
	for _, want := range []string{"📡 qakit radar mode=project", "🟡 minor", "🔵 runtime", "@playwright/test", "k6", "New trace viewer improvements."} {
		if !strings.Contains(got, want) {
			t.Errorf("radar output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "tsx") {
		t.Errorf("expected up-to-date tsx to be hidden with --outdated-only:\n%s", got)
	}

	// 2. Plain mode
	out.Reset()
	cmd = NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"radar", "--dir", dir, "--plain"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("radar --plain failed: %v", err)
	}
	if !strings.Contains(out.String(), "[MINOR]") || !strings.Contains(out.String(), "[OK]") || strings.Contains(out.String(), "📡") {
		t.Errorf("unexpected --plain output:\n%s", out.String())
	}

	// 3. JSON mode
	out.Reset()
	cmd = NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"radar", "--dir", dir, "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("radar --json failed: %v", err)
	}
	var rep toolradar.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal radar JSON: %v\n%s", err, out.String())
	}
	if rep.Summary.Total != 3 || rep.Summary.Minor != 1 || rep.Summary.UpToDate != 1 || rep.Summary.Unpinned != 1 {
		t.Errorf("unexpected radar summary: %+v", rep.Summary)
	}

	// 4. Markdown mode
	out.Reset()
	cmd = NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"radar", "--dir", dir, "--markdown"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("radar --markdown failed: %v", err)
	}
	if !strings.Contains(out.String(), "# 📡 qakit Tool Radar") {
		t.Errorf("unexpected --markdown output:\n%s", out.String())
	}
}

func TestRadarCLIEmptyDirReturnsError(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"radar", "--dir", dir, "--plain"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when no manifests or tools exist in dir")
	}
}

func TestRadarCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"radar", "--dir", dir, "--timeout", "0s"}, "--timeout must be positive"},
		{[]string{"radar", "--dir", dir, "--json", "--markdown"}, "--json and --markdown cannot be combined"},
	}
	for _, tc := range cases {
		cmd := NewRootCmd()
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs(tc.args)
		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("args %v: got err=%v, want substring %q", tc.args, err, tc.want)
		}
	}
}
