package engine

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/engine/audit"
	"github.com/marekbrtkwcz/qakit/internal/engine/verify"
)

// workspaceRelLabel returns a clean slash-separated path of ws relative to root,
// or "." when ws is the root itself.
func workspaceRelLabel(root, ws string) string {
	if root == "" || ws == "" {
		return "."
	}
	absRoot, errR := filepath.Abs(root)
	absWS, errW := filepath.Abs(ws)
	if errR == nil && errW == nil {
		if rel, err := filepath.Rel(absRoot, absWS); err == nil {
			s := filepath.ToSlash(rel)
			if s == "" || s == "." {
				return "."
			}
			return s
		}
	}
	return filepath.ToSlash(ws)
}

func prefixWorkspacePath(wsRel, p string) string {
	p = filepath.ToSlash(p)
	if wsRel == "" || wsRel == "." {
		return p
	}
	return path.Join(wsRel, p)
}

func prefixFindings(wsRel string, in []AuditFinding) []AuditFinding {
	if len(in) == 0 {
		return nil
	}
	out := make([]AuditFinding, len(in))
	for i, f := range in {
		f.Path = prefixWorkspacePath(wsRel, f.Path)
		out[i] = f
	}
	return out
}

// WriteAuditRecursiveSARIF merges per-workspace audit findings, waivers, opt-ins,
// and baselined entries into a single SARIF 2.1.0 report whose artifact URIs are
// normalized relative to the monorepo root (%SRCROOT%).
func WriteAuditRecursiveSARIF(w io.Writer, res RecursiveAuditResult, toolVersion string) error {
	combined := AuditResult{
		Dir:    res.Root,
		Passed: res.Passed(),
	}
	for _, ws := range res.Workspaces {
		if ws.Err != "" {
			continue
		}
		rel := workspaceRelLabel(res.Root, ws.Dir)
		combined.ScannedFiles += ws.Audit.ScannedFiles
		combined.Unwaived += ws.Audit.Unwaived
		combined.Invalid += ws.Audit.Invalid
		combined.Expired += ws.Audit.Expired
		combined.Waived += ws.Audit.Waived
		combined.OptedIn += ws.Audit.OptedIn
		combined.Baselined += ws.Audit.Baselined
		combined.ExpiringSoon += ws.Audit.ExpiringSoon
		combined.Findings = append(combined.Findings, prefixFindings(rel, ws.Audit.Findings)...)
		combined.Waivers = append(combined.Waivers, prefixFindings(rel, ws.Audit.Waivers)...)
		combined.OptIns = append(combined.OptIns, prefixFindings(rel, ws.Audit.OptIns)...)
		combined.BaselinedFindings = append(combined.BaselinedFindings, prefixFindings(rel, ws.Audit.BaselinedFindings)...)
		combined.ExpiringWaivers = append(combined.ExpiringWaivers, prefixFindings(rel, ws.Audit.ExpiringWaivers)...)
	}
	return audit.WriteSARIF(w, combined, toolVersion)
}

type recursiveJUnitSuites struct {
	XMLName  xml.Name              `xml:"testsuites"`
	Name     string                `xml:"name,attr"`
	Tests    int                   `xml:"tests,attr"`
	Failures int                   `xml:"failures,attr"`
	Time     string                `xml:"time,attr"`
	Suites   []recursiveJUnitSuite `xml:"testsuite"`
}

type recursiveJUnitSuite struct {
	Name     string               `xml:"name,attr"`
	Tests    int                  `xml:"tests,attr"`
	Failures int                  `xml:"failures,attr"`
	Time     string               `xml:"time,attr"`
	Cases    []recursiveJUnitCase `xml:"testcase"`
}

type recursiveJUnitCase struct {
	Name      string                 `xml:"name,attr"`
	ClassName string                 `xml:"classname,attr"`
	Time      string                 `xml:"time,attr"`
	Failure   *recursiveJUnitFailure `xml:"failure,omitempty"`
	Skipped   *recursiveJUnitSkipped `xml:"skipped,omitempty"`
}

type recursiveJUnitFailure struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr,omitempty"`
	Body    string `xml:",chardata"`
}

type recursiveJUnitSkipped struct {
	Message string `xml:"message,attr,omitempty"`
}

// WriteVerifyRecursiveJUnit writes a single JUnit XML document with one
// <testsuite> per workspace so monorepo CI needs only one test-report upload.
func WriteVerifyRecursiveJUnit(w io.Writer, res RecursiveVerifyResult) error {
	root := recursiveJUnitSuites{
		Name: "qakit verify --recursive",
	}
	var totalMs int64

	for _, ws := range res.Workspaces {
		rel := workspaceRelLabel(res.Root, ws.Dir)
		suite := recursiveJUnitSuite{Name: rel}
		var suiteMs int64

		if ws.Err != "" {
			suite.Tests = 1
			suite.Failures = 1
			suite.Cases = append(suite.Cases, recursiveJUnitCase{
				Name:      "workspace",
				ClassName: "qakit.verify." + rel,
				Time:      "0.000",
				Failure: &recursiveJUnitFailure{
					Message: ws.Err,
					Type:    "workspace-error",
				},
			})
			suite.Time = "0.000"
			root.Suites = append(root.Suites, suite)
			root.Tests++
			root.Failures++
			continue
		}

		for _, g := range ws.Verify.Gates {
			suite.Tests++
			suiteMs += g.DurationMs
			tc := recursiveJUnitCase{
				Name:      fmt.Sprintf("%s (round %d)", g.Gate, g.Round),
				ClassName: fmt.Sprintf("qakit.verify.%s.%s", rel, g.Gate),
				Time:      fmt.Sprintf("%.3f", float64(g.DurationMs)/1000.0),
			}
			switch {
			case g.Cancelled:
				tc.Skipped = &recursiveJUnitSkipped{Message: "cancelled"}
			case g.ExitCode != 0 && g.Quarantined:
				tc.Skipped = &recursiveJUnitSkipped{Message: "quarantined gate failed (non-blocking)"}
			case g.ExitCode != 0:
				suite.Failures++
				msg := fmt.Sprintf("exit code %d", g.ExitCode)
				if g.TimedOut {
					msg = "gate timed out"
				}
				tc.Failure = &recursiveJUnitFailure{
					Message: msg,
					Type:    "gate-failure",
					Body:    strings.TrimSpace(g.Output),
				}
			}
			suite.Cases = append(suite.Cases, tc)
		}

		for _, expGate := range ws.Verify.ExpiredQuarantine {
			suite.Tests++
			suite.Failures++
			suite.Cases = append(suite.Cases, recursiveJUnitCase{
				Name:      fmt.Sprintf("%s (expired quarantine)", expGate),
				ClassName: fmt.Sprintf("qakit.verify.%s.%s", rel, expGate),
				Time:      "0.000",
				Failure: &recursiveJUnitFailure{
					Message: fmt.Sprintf("quarantine expired for gate %s", expGate),
					Type:    "expired-quarantine",
				},
			})
		}

		suite.Time = fmt.Sprintf("%.3f", float64(suiteMs)/1000.0)
		root.Suites = append(root.Suites, suite)
		root.Tests += suite.Tests
		root.Failures += suite.Failures
		totalMs += suiteMs
	}

	root.Time = fmt.Sprintf("%.3f", float64(totalMs)/1000.0)
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(root); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

// WriteVerifyRecursiveSARIF merges per-workspace verify gate runs into a single
// SARIF 2.1.0 report, prefixing gate names with their workspace path.
func WriteVerifyRecursiveSARIF(w io.Writer, res RecursiveVerifyResult, toolVersion string) error {
	combined := VerifyResult{
		Dir:    res.Root,
		Passed: res.Passed(),
	}
	for _, ws := range res.Workspaces {
		if ws.Err != "" {
			continue
		}
		rel := workspaceRelLabel(res.Root, ws.Dir)
		for _, g := range ws.Verify.Gates {
			if rel != "." {
				g.Gate = rel + "/" + g.Gate
			}
			combined.Gates = append(combined.Gates, g)
		}
		combined.Failed += ws.Verify.Failed
		combined.Cancelled = combined.Cancelled || ws.Verify.Cancelled
		combined.Aborted = combined.Aborted || ws.Verify.Aborted
		for _, fg := range ws.Verify.FlakyGates {
			if rel != "." {
				fg = rel + "/" + fg
			}
			combined.FlakyGates = append(combined.FlakyGates, fg)
		}
		for _, qg := range ws.Verify.QuarantinedGates {
			if rel != "." {
				qg = rel + "/" + qg
			}
			combined.QuarantinedGates = append(combined.QuarantinedGates, qg)
		}
	}
	return verify.WriteSARIF(w, combined, toolVersion)
}

// WriteCheckRecursiveSARIF writes a combined SARIF 2.1.0 report merging audit
// and verify results across all workspaces of a recursive check run.
func WriteCheckRecursiveSARIF(w io.Writer, res RecursiveCheckResult, toolVersion string) error {
	auditAgg := RecursiveAuditResult{Root: res.Root}
	verifyAgg := RecursiveVerifyResult{Root: res.Root}
	hasAudit := false
	hasVerify := false

	for _, ws := range res.Workspaces {
		if ws.Err != "" {
			continue
		}
		if ws.Check.Audit != nil {
			hasAudit = true
			auditAgg.Workspaces = append(auditAgg.Workspaces, WorkspaceAudit{
				Dir:   ws.Dir,
				Audit: *ws.Check.Audit,
			})
		}
		if ws.Check.Verify != nil {
			hasVerify = true
			verifyAgg.Workspaces = append(verifyAgg.Workspaces, WorkspaceVerify{
				Dir:    ws.Dir,
				Verify: *ws.Check.Verify,
			})
		}
	}

	var runs []json.RawMessage
	appendRuns := func(raw []byte) error {
		var doc struct {
			Runs []json.RawMessage `json:"runs"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return err
		}
		runs = append(runs, doc.Runs...)
		return nil
	}

	if hasAudit {
		var buf bytes.Buffer
		if err := WriteAuditRecursiveSARIF(&buf, auditAgg, toolVersion); err != nil {
			return err
		}
		if err := appendRuns(buf.Bytes()); err != nil {
			return err
		}
	}
	if hasVerify {
		var buf bytes.Buffer
		if err := WriteVerifyRecursiveSARIF(&buf, verifyAgg, toolVersion); err != nil {
			return err
		}
		if err := appendRuns(buf.Bytes()); err != nil {
			return err
		}
	}
	if runs == nil {
		runs = []json.RawMessage{}
	}
	out := struct {
		Schema  string            `json:"$schema"`
		Version string            `json:"version"`
		Runs    []json.RawMessage `json:"runs"`
	}{
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Version: "2.1.0",
		Runs:    runs,
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// WriteCheckRecursiveJUnit writes a single JUnit XML document covering the
// verify stage of every workspace in a recursive check run.
func WriteCheckRecursiveJUnit(w io.Writer, res RecursiveCheckResult) error {
	verifyAgg := RecursiveVerifyResult{Root: res.Root}
	for _, ws := range res.Workspaces {
		if ws.Err != "" {
			verifyAgg.Workspaces = append(verifyAgg.Workspaces, WorkspaceVerify{Dir: ws.Dir, Err: ws.Err})
			continue
		}
		if ws.Check.Verify != nil {
			verifyAgg.Workspaces = append(verifyAgg.Workspaces, WorkspaceVerify{Dir: ws.Dir, Verify: *ws.Check.Verify})
		}
	}
	return WriteVerifyRecursiveJUnit(w, verifyAgg)
}
