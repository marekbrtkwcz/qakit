package verify

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// Presented reports: `qakit verify --junit report.xml --sarif report.sarif`
// renders a finished run for CI dashboards (JUnit) and code scanning (SARIF).
// Both writers are pure: they never touch the filesystem, so the CLI owns paths
// and tests can assert on the rendered bytes.

// sarifSchema pins the SARIF 2.1.0 schema URL that GitHub code scanning expects.
const sarifSchema = "https://json.schemastore.org/sarif-2.1.0.json"

// ansiEscape matches CSI/SGR color codes and OSC sequences (e.g. terminal
// hyperlinks `\x1b]8;;...\x07`) that would otherwise land in reports as noise.
var ansiEscape = regexp.MustCompile("\x1b(?:\\[[0-9;?]*[ -/]*[@-~]|\\][^\x07\x1b]*(?:\x07|\x1b\\\\))")

// stripANSI removes terminal color sequences from captured gate output.
func stripANSI(s string) string { return ansiEscape.ReplaceAllString(s, "") }

// xmlSafe strips ANSI sequences and control characters that XML 1.0 cannot
// represent, so a failing gate's raw output can never produce a corrupt report.
func xmlSafe(s string) string {
	s = stripANSI(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteRune(r)
		case r < 0x20:
			// XML 1.0 forbids these control characters outright.
		case r == 0xFFFE || r == 0xFFFF:
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

type junitTestSuites struct {
	XMLName  xml.Name         `xml:"testsuites"`
	Name     string           `xml:"name,attr"`
	Tests    int              `xml:"tests,attr"`
	Failures int              `xml:"failures,attr"`
	Time     string           `xml:"time,attr"`
	Suites   []junitTestSuite `xml:"testsuite"`
}

type junitTestSuite struct {
	Name     string          `xml:"name,attr"`
	Tests    int             `xml:"tests,attr"`
	Failures int             `xml:"failures,attr"`
	Time     string          `xml:"time,attr"`
	Cases    []junitTestCase `xml:"testcase"`
}

type junitTestCase struct {
	Name      string        `xml:"name,attr"`
	Classname string        `xml:"classname,attr"`
	Time      string        `xml:"time,attr"`
	Failure   *junitFailure `xml:"failure,omitempty"`
	SystemOut string        `xml:"system-out,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr,omitempty"`
	Body    string `xml:",chardata"`
}

// WriteJUnit renders a verify run as JUnit XML: one <testsuite> per round and
// one <testcase> per gate run, so CI dashboards keep the "green twice"
// structure visible and a timeout/exit code shows up as a test failure.
func WriteJUnit(w io.Writer, res Result) error {
	roundDuration := make(map[int]int64, res.Rounds)
	for _, run := range res.Gates {
		roundDuration[run.Round] += run.DurationMs
	}

	suites := make([]junitTestSuite, 0, res.Rounds)
	index := make(map[int]int, res.Rounds)
	for _, run := range res.Gates {
		pos, ok := index[run.Round]
		if !ok {
			suites = append(suites, junitTestSuite{
				Name: fmt.Sprintf("qakit verify %s round %d", res.Preset, run.Round),
				Time: seconds(roundDuration[run.Round]),
			})
			pos = len(suites) - 1
			index[run.Round] = pos
		}
		suite := &suites[pos]
		suite.Tests++

		tc := junitTestCase{
			Name:      run.Gate,
			Classname: "qakit.verify." + run.Gate,
			Time:      seconds(run.DurationMs),
			// The command documents what ran; the (potentially huge) output is
			// only attached to a failing case.
			SystemOut: xmlSafe("$ " + strings.Join(run.Command, " ")),
		}
		if run.ExitCode != 0 {
			suite.Failures++
			tc.Failure = &junitFailure{
				Message: xmlSafe(failureMessage(run)),
				Type:    failureType(run),
				Body:    xmlSafe(run.Output),
			}
		}
		suite.Cases = append(suite.Cases, tc)
	}

	doc := junitTestSuites{
		Name:   "qakit verify",
		Suites: suites,
	}
	var totalMs int64
	for _, run := range res.Gates {
		doc.Tests++
		totalMs += run.DurationMs
		if run.ExitCode != 0 {
			doc.Failures++
		}
	}
	doc.Time = seconds(totalMs)

	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

func failureMessage(run GateRun) string {
	if run.Cancelled {
		return fmt.Sprintf("gate %q cancelled (%dms)", run.Gate, run.DurationMs)
	}
	if run.TimedOut {
		return fmt.Sprintf("gate %q timed out (%dms)", run.Gate, run.DurationMs)
	}
	return fmt.Sprintf("gate %q exited with status %d", run.Gate, run.ExitCode)
}

func failureType(run GateRun) string {
	if run.Cancelled {
		return "cancelled"
	}
	if run.TimedOut {
		return "timeout"
	}
	return "exit-code"
}

func seconds(ms int64) string {
	return strconv.FormatFloat(float64(ms)/1000, 'f', 3, 64)
}

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool        sarifTool         `json:"tool"`
	Invocations []sarifInvocation `json:"invocations"`
	Results     []sarifResult     `json:"results"`
}

type sarifInvocation struct {
	ExecutionSuccessful bool           `json:"executionSuccessful"`
	Properties          map[string]any `json:"properties,omitempty"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	InformationURI string      `json:"informationUri,omitempty"`
	Version        string      `json:"version,omitempty"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID               string         `json:"id"`
	Name             string         `json:"name,omitempty"`
	ShortDescription sarifText      `json:"shortDescription"`
	Properties       map[string]any `json:"properties,omitempty"`
}

type sarifResult struct {
	RuleID     string          `json:"ruleId"`
	Level      string          `json:"level"`
	Message    sarifText       `json:"message"`
	Locations  []sarifLocation `json:"locations"`
	Properties map[string]any  `json:"properties,omitempty"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

type sarifText struct {
	Text string `json:"text"`
}

// WriteSARIF renders the failing gate runs as SARIF 2.1.0 results, one rule per
// configured gate, so `qakit verify --sarif` uploads straight to code scanning.
// A green run produces zero results, which is the correct "no findings" state.
func WriteSARIF(w io.Writer, res Result, toolVersion string) error {
	rules := make([]sarifRule, 0, len(res.ConfiguredGates))
	seen := make(map[string]bool, len(res.ConfiguredGates))
	for _, run := range res.Gates {
		if seen[run.Gate] {
			continue
		}
		seen[run.Gate] = true
		rules = append(rules, sarifRule{
			ID:               run.Gate,
			Name:             run.Gate,
			ShortDescription: sarifText{Text: "$ " + stripANSI(strings.Join(run.Command, " "))},
		})
	}
	for _, name := range res.ConfiguredGates {
		if seen[name] {
			continue
		}
		// A gate configured but never executed (fail-fast) still gets a rule so
		// the report documents the full gate list.
		seen[name] = true
		rules = append(rules, sarifRule{ID: name, Name: name, ShortDescription: sarifText{Text: name}})
	}

	results := make([]sarifResult, 0, res.Failed)
	for _, run := range res.Gates {
		if run.ExitCode == 0 {
			continue
		}
		results = append(results, sarifResult{
			RuleID:  run.Gate,
			Level:   "error",
			Message: sarifText{Text: failureMessage(run)},
			Locations: []sarifLocation{{
				PhysicalLocation: sarifPhysicalLocation{
					ArtifactLocation: sarifArtifactLocation{URI: manifest.FileName},
				},
			}},
			Properties: map[string]any{
				"round":      run.Round,
				"command":    run.Command,
				"exitCode":   run.ExitCode,
				"durationMs": run.DurationMs,
				"timedOut":   run.TimedOut,
				"cancelled":  run.Cancelled,
				"output":     stripANSI(run.Output),
			},
		})
	}

	invocation := sarifInvocation{
		ExecutionSuccessful: res.Passed,
		Properties: map[string]any{
			"preset":    res.Preset,
			"modules":   res.Modules,
			"rounds":    res.Rounds,
			"gates":     res.ConfiguredGates,
			"failFast":  res.FailFast,
			"aborted":   res.Aborted,
			"cancelled": res.Cancelled,
		},
	}

	log := sarifLog{
		Schema:  sarifSchema,
		Version: "2.1.0",
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name:           "qakit verify",
				InformationURI: "https://github.com/marekbrtkwcz/qakit",
				Version:        toolVersion,
				Rules:          rules,
			}},
			Invocations: []sarifInvocation{invocation},
			Results:     results,
		}},
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(log)
}
