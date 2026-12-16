package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
)

// CheckOptions configures the combined `qakit check` workflow (doctor + status +
// audit + verify in one pass).
type CheckOptions struct {
	Dir           string
	QakitVersion  string
	SkipDoctor    bool
	SkipStatus    bool
	SkipAudit     bool
	SkipTrace     bool
	SkipVerify    bool
	Trace         bool // always include trace stage even when no test plans exist
	TracePlansDir string
	TraceStrict   bool
	FailFast      bool
	Ratchet       bool
	// Since is one git ref scoping two stages: the audit (and its ratchet
	// base) only looks at changes since it, and the verify stage runs only
	// gates whose "paths" globs match those changes.
	Since string
	// Gates, Tags, ShardIndex, and ShardCount narrow the verify stage exactly
	// like the equivalent `qakit verify` flags.
	Gates                 []string
	Tags                  []string
	ShardIndex            int
	ShardCount            int
	Exclude               []string
	Rounds                int
	Timeout               time.Duration
	OverlayApprover       OverlayApprover
	RequireCommittedGates bool
	Context               context.Context
	VerifyHooks           VerifyHooks
}

// CheckStage summarizes one stage of `qakit check`.
type CheckStage struct {
	Name     string `json:"name"`
	Status   string `json:"status"` // pass | fail | skip
	ExitCode int    `json:"exitCode"`
	Detail   string `json:"detail"`
}

// CheckDoctorResult captures the doctor stage summary inside CheckResult.
type CheckDoctorResult struct {
	MissingRequired int                  `json:"missingRequired"`
	Tools           []doctor.CheckResult `json:"tools"`
	Warnings        []string             `json:"warnings,omitempty"`
}

// CheckResult is the unified output of `qakit check` / `qakit_check`.
type CheckResult struct {
	Dir      string             `json:"dir"`
	Passed   bool               `json:"passed"`
	ExitCode int                `json:"exitCode"`
	Stages   []CheckStage       `json:"stages"`
	Doctor   *CheckDoctorResult `json:"doctor,omitempty"`
	Status   *StatusResult      `json:"status,omitempty"`
	Audit    *AuditResult       `json:"audit,omitempty"`
	Trace    *TraceResult       `json:"trace,omitempty"`
	Verify   *VerifyResult      `json:"verify,omitempty"`
}

// Check executes doctor, status, audit, and verify in a single pass with a
// unified exit code, JSON report, combined SARIF, and Markdown summary.
func Check(opts CheckOptions) (CheckResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	res := CheckResult{
		Dir:    opts.Dir,
		Passed: true,
	}

	recordExit := func(code int) {
		if code == 0 {
			return
		}
		res.Passed = false
		if res.ExitCode == 0 {
			res.ExitCode = code
		}
	}

	// 1. doctor
	if opts.SkipDoctor {
		res.Stages = append(res.Stages, CheckStage{Name: "doctor", Status: "skip", Detail: "skipped by flag"})
	} else {
		tools, m, err := doctor.RunForDir(nil, opts.Dir, runtime.GOOS, nil)
		if err != nil {
			recordExit(1)
			res.Stages = append(res.Stages, CheckStage{Name: "doctor", Status: "fail", ExitCode: 1, Detail: err.Error()})
		} else {
			missing := 0
			for _, t := range tools {
				if !t.Satisfied() && !t.Tool.Optional {
					missing++
				}
			}
			warnings := doctor.RepoWarningsWithVersion(opts.Dir, m, opts.QakitVersion)
			res.Doctor = &CheckDoctorResult{
				MissingRequired: missing,
				Tools:           tools,
				Warnings:        warnings,
			}
			if missing > 0 {
				recordExit(1)
				res.Stages = append(res.Stages, CheckStage{
					Name:     "doctor",
					Status:   "fail",
					ExitCode: 1,
					Detail:   fmt.Sprintf("%d required tool(s) missing or outdated", missing),
				})
			} else {
				res.Stages = append(res.Stages, CheckStage{
					Name:   "doctor",
					Status: "pass",
					Detail: fmt.Sprintf("%d tool(s) checked, 0 required missing", len(tools)),
				})
			}
		}
		if opts.FailFast && !res.Passed {
			return res, nil
		}
	}

	// 2. status
	if opts.SkipStatus {
		res.Stages = append(res.Stages, CheckStage{Name: "status", Status: "skip", Detail: "skipped by flag"})
	} else {
		st, err := Status(StatusOptions{
			Dir:             opts.Dir,
			QakitVersion:    opts.QakitVersion,
			OverlayApprover: opts.OverlayApprover,
		})
		if err != nil {
			recordExit(1)
			res.Stages = append(res.Stages, CheckStage{Name: "status", Status: "fail", ExitCode: 1, Detail: err.Error()})
		} else {
			res.Status = &st
			if st.HasDrift() {
				recordExit(2)
				res.Stages = append(res.Stages, CheckStage{
					Name:     "status",
					Status:   "fail",
					ExitCode: 2,
					Detail:   fmt.Sprintf("drift: %d modified, %d outdated, %d missing, %d orphaned", st.Modified, st.Outdated, st.Missing, st.Orphaned),
				})
			} else {
				res.Stages = append(res.Stages, CheckStage{
					Name:   "status",
					Status: "pass",
					Detail: fmt.Sprintf("%d ok, 0 drift", st.OK),
				})
			}
		}
		if opts.FailFast && !res.Passed {
			return res, nil
		}
	}

	// 3. audit
	if opts.SkipAudit {
		res.Stages = append(res.Stages, CheckStage{Name: "audit", Status: "skip", Detail: "skipped by flag"})
	} else {
		au, err := Audit(AuditOptions{
			Dir:     opts.Dir,
			Exclude: opts.Exclude,
			Since:   opts.Since,
			Ratchet: opts.Ratchet,
		})
		if err != nil {
			recordExit(1)
			res.Stages = append(res.Stages, CheckStage{Name: "audit", Status: "fail", ExitCode: 1, Detail: err.Error()})
		} else {
			res.Audit = &au
			if !au.Passed {
				recordExit(2)
				res.Stages = append(res.Stages, CheckStage{
					Name:     "audit",
					Status:   "fail",
					ExitCode: 2,
					Detail:   fmt.Sprintf("%d finding(s) (%d unwaived, %d invalid, %d expired)", len(au.Findings), au.Unwaived, au.Invalid, au.Expired),
				})
			} else {
				res.Stages = append(res.Stages, CheckStage{
					Name:   "audit",
					Status: "pass",
					Detail: fmt.Sprintf("%d scanned, 0 findings (%d active waiver(s), %d opt-in(s))", au.ScannedFiles, au.Waived, au.OptedIn),
				})
			}
		}
		if opts.FailFast && !res.Passed {
			return res, nil
		}
	}

	// 3b. trace (opt-in via Trace or TraceStrict so existing repos with legacy
	// docs/test-plans files do not break unexpectedly on `qakit check`).
	if (opts.Trace || opts.TraceStrict) && !opts.SkipTrace {
		tr, terr := Trace(TraceOptions{
			Dir:      opts.Dir,
			PlansDir: opts.TracePlansDir,
			Strict:   opts.TraceStrict,
			Since:    opts.Since, // PR view: new plan scenarios must be covered
		})
		if terr != nil {
			recordExit(1)
			res.Stages = append(res.Stages, CheckStage{Name: "trace", Status: "fail", ExitCode: 1, Detail: terr.Error()})
		} else {
			res.Trace = &tr
			if !tr.Passed {
				recordExit(2)
				res.Stages = append(res.Stages, CheckStage{
					Name:     "trace",
					Status:   "fail",
					ExitCode: 2,
					Detail:   fmt.Sprintf("%d/%d covered (%.1f%%), %d uncovered, %d orphaned", tr.CoveredCount, tr.TotalPlanned, tr.CoveragePct, len(tr.Uncovered), len(tr.Orphaned)),
				})
			} else {
				res.Stages = append(res.Stages, CheckStage{
					Name:   "trace",
					Status: "pass",
					Detail: fmt.Sprintf("%d/%d scenarios covered (%.1f%%)", tr.CoveredCount, tr.TotalPlanned, tr.CoveragePct),
				})
			}
		}
		if opts.FailFast && !res.Passed {
			return res, nil
		}
	}

	// 4. verify
	if opts.SkipVerify {
		res.Stages = append(res.Stages, CheckStage{Name: "verify", Status: "skip", Detail: "skipped by flag"})
	} else {
		vr, err := Verify(VerifyOptions{
			Dir:                   opts.Dir,
			Gates:                 opts.Gates,
			Tags:                  opts.Tags,
			ShardIndex:            opts.ShardIndex,
			ShardCount:            opts.ShardCount,
			ChangedBase:           opts.Since, // one ref, two stages: audit scope + gate selection
			Rounds:                opts.Rounds,
			Timeout:               opts.Timeout,
			FailFast:              opts.FailFast,
			RequireCommittedGates: opts.RequireCommittedGates,
			Context:               opts.Context,
			Hooks:                 opts.VerifyHooks,
		})
		if err != nil {
			recordExit(1)
			res.Stages = append(res.Stages, CheckStage{Name: "verify", Status: "fail", ExitCode: 1, Detail: err.Error()})
		} else {
			res.Verify = &vr
			switch {
			case vr.Cancelled:
				recordExit(130)
				res.Stages = append(res.Stages, CheckStage{Name: "verify", Status: "fail", ExitCode: 130, Detail: "cancelled before completion"})
			case len(vr.Gates) == 0:
				res.Stages = append(res.Stages, CheckStage{Name: "verify", Status: "skip", Detail: vr.Note})
			case !vr.Passed:
				recordExit(4)
				detail := fmt.Sprintf("%d failed across %d round(s)", vr.Failed, vr.Rounds)
				if len(vr.FlakyGates) > 0 {
					detail += fmt.Sprintf(" (flaky: %s)", strings.Join(vr.FlakyGates, ", "))
				}
				res.Stages = append(res.Stages, CheckStage{Name: "verify", Status: "fail", ExitCode: 4, Detail: detail})
			default:
				res.Stages = append(res.Stages, CheckStage{
					Name:   "verify",
					Status: "pass",
					Detail: fmt.Sprintf("%d gate run(s) green across %d round(s)", len(vr.Gates), vr.Rounds),
				})
			}
		}
	}

	return res, nil
}

// WriteCheckSARIF merges the audit and verify SARIF 2.1.0 runs from res into a
// single SARIF document so CI only needs one upload-sarif step.
func WriteCheckSARIF(w io.Writer, res CheckResult, toolVersion string) error {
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

	if res.Audit != nil {
		var buf bytes.Buffer
		if err := WriteAuditSARIF(&buf, *res.Audit, toolVersion); err != nil {
			return err
		}
		if err := appendRuns(buf.Bytes()); err != nil {
			return err
		}
	}
	if res.Verify != nil && len(res.Verify.Gates) > 0 {
		var buf bytes.Buffer
		if err := WriteSARIF(&buf, *res.Verify, toolVersion); err != nil {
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
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

// WriteCheckMarkdown renders a GitHub-Flavored Markdown summary suitable for
// $GITHUB_STEP_SUMMARY or PR comments.
func WriteCheckMarkdown(w io.Writer, res CheckResult) error {
	verdict := "PASS"
	if !res.Passed {
		verdict = fmt.Sprintf("FAIL (exit %d)", res.ExitCode)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "## qakit check — %s\n\n", verdict)
	sb.WriteString("| Stage | Status | Details |\n")
	sb.WriteString("| :--- | :--- | :--- |\n")
	for _, st := range res.Stages {
		badge := strings.ToUpper(st.Status)
		detail := strings.ReplaceAll(st.Detail, "|", "\\|")
		fmt.Fprintf(&sb, "| `%s` | **%s** | %s |\n", st.Name, badge, detail)
	}
	if res.Audit != nil && len(res.Audit.Findings) > 0 {
		sb.WriteString("\n### Audit Findings\n\n")
		limit := len(res.Audit.Findings)
		if limit > 20 {
			limit = 20
		}
		for _, f := range res.Audit.Findings[:limit] {
			fmt.Fprintf(&sb, "- `%s:%d` (**%s**, %s): `%s`\n", f.Path, f.Line, f.Rule, f.Status, strings.ReplaceAll(f.Snippet, "`", "'"))
		}
		if len(res.Audit.Findings) > limit {
			fmt.Fprintf(&sb, "- ... and %d more finding(s)\n", len(res.Audit.Findings)-limit)
		}
	}
	if res.Verify != nil && len(res.Verify.FlakyGates) > 0 {
		fmt.Fprintf(&sb, "\n> **Flaky gates:** `%s` (passed in one round and failed in the other — stabilize the test, not product logic).\n", strings.Join(res.Verify.FlakyGates, "`, `"))
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

// WriteCheckPRComment renders one compact GitHub-Flavored Markdown block for a
// PR comment: stage verdicts (audit with ratchet, verify green-twice, trace),
// orphaned scenario IDs, and the flaky/failure delta against the previous
// recorded run (report --compare 1 semantics). History is optional — without
// at least 2 recorded runs the delta section says so instead of failing.
func WriteCheckPRComment(w io.Writer, res CheckResult, dir string) error {
	verdict := "✅ PASS"
	if !res.Passed {
		verdict = fmt.Sprintf("❌ FAIL (exit %d)", res.ExitCode)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "### 🧪 qakit check — %s\n\n", verdict)
	sb.WriteString("| Stage | Status | Details |\n| :--- | :--- | :--- |\n")
	for _, st := range res.Stages {
		icon := "⏩"
		switch st.Status {
		case "pass":
			icon = "✅"
		case "fail":
			icon = "❌"
		}
		detail := strings.ReplaceAll(st.Detail, "|", "\\|")
		fmt.Fprintf(&sb, "| %s `%s` | %s | %s |\n", icon, st.Name, strings.ToUpper(st.Status), detail)
	}

	if res.Trace != nil {
		fmt.Fprintf(&sb, "\n**Traceability:** %d/%d scenarios covered (%.1f%%), %d uncovered, %d orphaned ID(s)",
			res.Trace.CoveredCount, res.Trace.TotalPlanned, res.Trace.CoveragePct, len(res.Trace.Uncovered), len(res.Trace.Orphaned))
		if res.Trace.Since != "" {
			fmt.Fprintf(&sb, " (since `%s`)", res.Trace.Since)
		}
		sb.WriteString("\n")
		for _, sc := range res.Trace.Orphaned {
			fmt.Fprintf(&sb, "- 🚫 orphaned `%s` referenced at %s\n", sc.ID, strings.Join(sc.TestRefs, ", "))
		}
	}

	// Flaky delta vs the previous recorded run (report --compare 1).
	rep, rerr := Report(ReportOptions{Dir: dir, Compare: 1})
	if rerr == nil && rep.Compare != nil {
		c := rep.Compare
		fmt.Fprintf(&sb, "\n**Trend (vs previous run):** pass rate %.1f%% → %.1f%% (%+.1f pp), %d new flaky, %d new failure(s), regressed=%t\n",
			c.Before.PassRate, c.After.PassRate, c.PassRateDelta, len(c.NewFlaky), len(c.NewFailures), c.Regressed)
		for _, g := range c.NewFlaky {
			fmt.Fprintf(&sb, "- ⚠️ new flaky gate: `%s`\n", g)
		}
		for _, g := range c.NewFailures {
			fmt.Fprintf(&sb, "- ❌ new failing gate: `%s`\n", g)
		}
	} else {
		sb.WriteString("\n_Trend: no local history yet (needs ≥2 recorded runs for --compare 1)._\n")
	}

	_, err := io.WriteString(w, sb.String())
	return err
}
