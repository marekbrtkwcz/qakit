package engine

import (
	"fmt"
	"html/template"
	"io"
	"strings"
)

var reportHTMLTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"join": func(items []string) string { return strings.Join(items, ", ") },
	"fmtPct": func(v float64) string {
		return fmt.Sprintf("%.1f%%", v)
	},
	"fmtDrift": func(v float64) string {
		return fmt.Sprintf("%+.1f%%", v)
	},
	"fmtSec": func(v float64) string {
		return fmt.Sprintf("%.3fs", v)
	},
	"entryNotes": func(e HistoryEntry) string {
		var notes []string
		if len(e.FlakyGates) > 0 {
			notes = append(notes, "flaky: "+strings.Join(e.FlakyGates, ", "))
		}
		if len(e.FailedGates) > 0 {
			notes = append(notes, "failed: "+strings.Join(e.FailedGates, ", "))
		}
		if len(e.QuarantinedGates) > 0 {
			notes = append(notes, "quarantined: "+strings.Join(e.QuarantinedGates, ", "))
		}
		if e.AuditFindings > 0 {
			notes = append(notes, fmt.Sprintf("findings: %d", e.AuditFindings))
		}
		if e.Waived > 0 {
			notes = append(notes, fmt.Sprintf("waived: %d", e.Waived))
		}
		if len(notes) == 0 {
			return "—"
		}
		return strings.Join(notes, " · ")
	},
}).Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>qakit report — {{.Dir}}</title>
<style>
:root {
  color-scheme: light dark;
  --bg: #f8fafc; --card: #ffffff; --text: #0f172a; --muted: #475569; --border: #e2e8f0;
  --pass: #16a34a; --fail: #dc2626; --warn: #d97706; --accent: #2563eb;
}
@media (prefers-color-scheme: dark) {
  :root {
    --bg: #0b1220; --card: #111827; --text: #f1f5f9; --muted: #94a3b8; --border: #1e293b;
    --pass: #22c55e; --fail: #f87171; --warn: #fbbf24; --accent: #60a5fa;
  }
}
* { box-sizing: border-box; }
body { margin: 0; font-family: system-ui, -apple-system, Segoe UI, Roboto, sans-serif; background: var(--bg); color: var(--text); line-height: 1.5; }
.wrap { max-width: 1080px; margin: 0 auto; padding: 28px 20px 48px; }
header { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: baseline; gap: 8px; margin-bottom: 24px; }
h1 { margin: 0; font-size: 1.5rem; }
h2 { margin: 28px 0 12px; font-size: 1.1rem; }
.muted { color: var(--muted); font-size: 0.9rem; }
.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 14px; margin-bottom: 20px; }
.card { background: var(--card); border: 1px solid var(--border); border-radius: 12px; padding: 16px; }
.kpi-label { font-size: 0.8rem; text-transform: uppercase; letter-spacing: .04em; color: var(--muted); }
.kpi-val { font-size: 1.7rem; font-weight: 700; margin-top: 4px; }
.pass { color: var(--pass); }
.fail { color: var(--fail); }
.warn { color: var(--warn); }
.badge { display: inline-block; padding: 2px 8px; border-radius: 999px; font-size: 0.78rem; font-weight: 600; border: 1px solid var(--border); }
.badge.pass { border-color: var(--pass); }
.badge.fail { border-color: var(--fail); }
.badge.warn { border-color: var(--warn); }
.strip { display: flex; gap: 4px; flex-wrap: wrap; margin-top: 8px; }
.dot { width: 14px; height: 14px; border-radius: 4px; display: inline-block; }
.dot.pass { background: var(--pass); }
.dot.fail { background: var(--fail); }
table { width: 100%; border-collapse: collapse; background: var(--card); border: 1px solid var(--border); border-radius: 12px; overflow: hidden; font-size: 0.9rem; }
th, td { text-align: left; padding: 10px 12px; border-bottom: 1px solid var(--border); }
th { font-size: 0.78rem; text-transform: uppercase; letter-spacing: .04em; color: var(--muted); }
tr:last-child td { border-bottom: none; }
code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 0.85em; }
.alert { border-left: 4px solid var(--warn); background: var(--card); padding: 12px 14px; border-radius: 8px; margin-top: 12px; }
footer { margin-top: 32px; color: var(--muted); font-size: 0.8rem; }
</style>
</head>
<body>
<div class="wrap">
  <header>
    <h1>qakit report</h1>
    <div class="muted"><code>{{.Dir}}</code></div>
  </header>

  {{if and (or (not .Exists) (eq .TotalRuns 0)) (not .JUnit) (not .Pyramid)}}
  <div class="card">
    <strong>No local run history yet.</strong>
    <p class="muted">Record runs locally (strictly offline) with <code>qakit check --record</code> or <code>qakit verify --record</code>. History path: <code>{{.HistoryPath}}</code></p>
  </div>
  {{else}}

  {{if and .Exists (gt .TotalRuns 0)}}
  <div class="grid">
    <div class="card">
      <div class="kpi-label">Pass Rate (window {{.WindowRuns}})</div>
      <div class="kpi-val {{if ge .PassRate 90.0}}pass{{else if ge .PassRate 70.0}}warn{{else}}fail{{end}}">{{fmtPct .PassRate}}</div>
      <div class="muted">{{.PassedRuns}} passed · {{.FailedRuns}} failed</div>
    </div>
    <div class="card">
      <div class="kpi-label">Total Recorded Runs</div>
      <div class="kpi-val">{{.TotalRuns}}</div>
      <div class="strip">
        {{range .Recent}}<span class="dot {{if .Passed}}pass{{else}}fail{{end}}" title="{{.Timestamp}} · {{.Command}} · {{if .Passed}}PASS{{else}}FAIL{{end}}"></span>{{end}}
      </div>
    </div>
    <div class="card">
      <div class="kpi-label">Flaky Gates</div>
      <div class="kpi-val {{if gt (len .TopFlakyGates) 0}}warn{{else}}pass{{end}}">{{len .TopFlakyGates}}</div>
      <div class="muted">{{if gt (len .TopFlakyGates) 0}}{{range $i, $g := .TopFlakyGates}}{{if $i}}, {{end}}{{$g.Gate}} ({{$g.Count}}x){{end}}{{else}}none in window{{end}}</div>
    </div>
    <div class="card">
      <div class="kpi-label">Active Waivers</div>
      <div class="kpi-val">{{.Waivers.Latest}}</div>
      <div class="muted">{{if gt .Waivers.Samples 0}}trend {{.Waivers.First}} → {{.Waivers.Latest}} ({{printf "%+d" .Waivers.Delta}}){{else}}no audit samples{{end}}</div>
    </div>
  </div>
  {{end}}

  {{if .GateDurations}}
  <h2>Gate duration trends</h2>
  <table>
    <thead><tr><th>Gate</th><th>Samples</th><th>p50</th><th>p95</th><th>Latest</th><th>Drift</th></tr></thead>
    <tbody>
      {{range .GateDurations}}
      <tr>
        <td><code>{{.Gate}}</code></td>
        <td>{{.Samples}}</td>
        <td>{{.P50Ms}}ms</td>
        <td>{{.P95Ms}}ms</td>
        <td>{{.LatestMs}}ms</td>
        <td>{{fmtDrift .DriftPct}}{{if .Regression}} <span class="badge fail">REGRESSION</span>{{end}}</td>
      </tr>
      {{end}}
    </tbody>
  </table>
  {{end}}

  {{if .JUnit}}
  <h2>JUnit test-case diagnostics</h2>
  <p class="muted">Analyzed {{len .JUnit.Files}} file(s): {{.JUnit.TotalCases}} run(s), {{.JUnit.UniqueCases}} unique case(s), <strong>{{len .JUnit.FlakyCases}} flaky</strong>.</p>
  {{if .JUnit.FlakyCases}}
  <table>
    <thead><tr><th>Flaky test case</th><th>Passed</th><th>Failed</th><th>Max duration</th></tr></thead>
    <tbody>
      {{range .JUnit.FlakyCases}}
      <tr>
        <td><code>{{.ID}}</code></td>
        <td>{{.Passes}}</td>
        <td class="fail">{{.Failures}}</td>
        <td>{{fmtSec .MaxDurationSec}}</td>
      </tr>
      {{end}}
    </tbody>
  </table>
  {{end}}
  {{end}}

  {{if .Pyramid}}
  <h2>Test pyramid</h2>
  <table>
    <thead><tr><th>Layer</th><th>Files</th><th>Cases</th><th>Share</th></tr></thead>
    <tbody>
      {{range .Pyramid.Layers}}
      <tr>
        <td><code>{{.Layer}}</code></td>
        <td>{{.Files}}</td>
        <td>{{.Cases}}</td>
        <td>{{fmtPct .Pct}}</td>
      </tr>
      {{end}}
    </tbody>
  </table>
  {{if .Pyramid.InvertedPyramid}}
  <div class="alert"><strong>Warning:</strong> {{.Pyramid.Warning}}</div>
  {{end}}
  {{end}}

  {{if .Recent}}
  <h2>Recent runs</h2>
  <table>
    <thead><tr><th>Timestamp</th><th>Command</th><th>Result</th><th>Notes</th></tr></thead>
    <tbody>
      {{range .Recent}}
      <tr>
        <td><code>{{.Timestamp}}</code></td>
        <td><code>{{.Command}}</code></td>
        <td><span class="badge {{if .Passed}}pass{{else}}fail{{end}}">{{if .Passed}}PASS{{else}}FAIL{{end}}</span></td>
        <td>{{entryNotes .}}</td>
      </tr>
      {{end}}
    </tbody>
  </table>
  {{end}}

  {{end}}
  <footer>Generated offline by <code>qakit report --html</code> · Zero external assets</footer>
</div>
</body>
</html>
`))

// WriteReportHTML renders a self-contained single-file HTML report (no external
// CSS/JS/CDN dependencies) suitable for local viewing or CI build artifacts.
func WriteReportHTML(w io.Writer, res ReportResult) error {
	return reportHTMLTemplate.Execute(w, res)
}
