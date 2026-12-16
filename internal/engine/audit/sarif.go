package audit

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

const sarifSchema = "https://json.schemastore.org/sarif-2.1.0.json"

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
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
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	ShortDescription sarifText `json:"shortDescription"`
	Help             sarifText `json:"help"`
}

type sarifResult struct {
	RuleID       string             `json:"ruleId"`
	Level        string             `json:"level"`
	Message      sarifText          `json:"message"`
	Locations    []sarifLocation    `json:"locations"`
	Suppressions []sarifSuppression `json:"suppressions,omitempty"`
	Properties   map[string]any     `json:"properties,omitempty"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           sarifRegion           `json:"region"`
}

type sarifArtifactLocation struct {
	URI       string `json:"uri"`
	URIBaseID string `json:"uriBaseId"`
}

type sarifRegion struct {
	StartLine int `json:"startLine"`
}

type sarifSuppression struct {
	Kind          string `json:"kind"`
	Justification string `json:"justification,omitempty"`
}

type sarifText struct {
	Text string `json:"text"`
}

const waiverHelp = `Add an adjacent comment: qakit-waiver: owner=@name expires=YYYY-MM-DD reason="why"`

var ruleDescriptions = map[Rule]string{
	RuleSkipTest:          "Test skipped or focused without a valid qakit-waiver",
	RuleSuppressLint:      "Lint rule suppressed without a valid qakit-waiver",
	RuleSuppressType:      "Type check suppressed without a valid qakit-waiver",
	RuleCIContinueOnError: "CI step allowed to fail (continue-on-error) without a valid qakit-waiver",
	RuleTautologyAssert:   "Tautological assertion (e.g. expect(true).toBe(true), assert True) without a valid qakit-waiver",
	RuleEmptyCatch:        "Empty catch/except block swallowing errors in a test without a valid qakit-waiver",
	RuleEmptyTest:         "Empty test body with no assertions without a valid qakit-waiver",
	RuleRunnerWeakening:   "Test runner configured to pass with no tests, deselect tests, or silently retry failures (--passWithNoTests, -k not, --deselect, retries > 0)",
	RuleRatchetRegression: "Quality gate ratchet regressed (coverage threshold lowered or waiver/baseline debt increased)",
	RuleHardSleep:         "Arbitrary fixed sleep in a test (waitForTimeout, driver.pause, time.sleep, time.Sleep, cy.wait(ms)) without a valid qakit-waiver",
	RuleForcedAction:      "Forced UI action (force: true / force=True) bypassing actionability checks without a valid qakit-waiver",
	RuleFragileSelector:   "Fragile positional or XPath selector (.nth(N), locator(\"xpath=...\"), $(\"//...\")) without a valid qakit-waiver",
	RuleDebugLeftover:     "Interactive debug leftover (page.pause, debugger, breakpoint, pdb.set_trace) without a valid qakit-waiver",
	RuleInsecureClient:    "TLS verification disabled (verify=False, InsecureSkipVerify: true, ignoreHTTPSErrors: true) without a valid qakit-waiver",
	RuleHardcodedSecret:   "Hardcoded credential, JWT bearer token, or private key in a test file without a valid qakit-waiver",
	RuleProdURLInTest:     "Hardcoded production URL in a test file instead of environment configuration without a valid qakit-waiver",
	RuleDuplicateTest:     "Test name duplicated across files without a valid qakit-waiver",
	RuleMissingTimeout:    "Playwright spec without an explicit timeout (none in the file, none in playwright.config) without a valid qakit-waiver",
	RuleAssertionFreeTest: "Test body contains no assertion at all (multi-line safe) without a valid qakit-waiver",
	RuleWeakOnlyAssert:    "Every assertion in the test is weak (toBeDefined/toBeTruthy/toBeNull, assert x is not None, t.Fail) without a valid qakit-waiver",
	RuleSwallowedError:    "Multi-line catch/except whose body only returns/continues/breaks, silently discarding the error, without a valid qakit-waiver",
}

var allSARIFRules = []Rule{
	RuleSkipTest,
	RuleSuppressLint,
	RuleSuppressType,
	RuleCIContinueOnError,
	RuleTautologyAssert,
	RuleEmptyCatch,
	RuleEmptyTest,
	RuleRunnerWeakening,
	RuleRatchetRegression,
	RuleHardSleep,
	RuleForcedAction,
	RuleFragileSelector,
	RuleDebugLeftover,
	RuleInsecureClient,
	RuleHardcodedSecret,
	RuleProdURLInTest,
	RuleDuplicateTest,
	RuleMissingTimeout,
	RuleAssertionFreeTest,
	RuleWeakOnlyAssert,
	RuleSwallowedError,
}

// WriteSARIF renders an audit as SARIF 2.1.0 for code scanning: every
// unwaived, invalid, or expired finding is an error at its file and line, and
// every active waiver is a result carrying an in-source suppression with the
// waiver's owner, expiry, and reason, so reviewers see what is waived and why.
// Findings accepted by the audit baseline carry an external suppression.
// Paths are relative to the scanned directory (uriBaseId %SRCROOT%).
func WriteSARIF(w io.Writer, res Result, toolVersion string) error {
	rules := make([]sarifRule, 0, len(allSARIFRules))
	for _, r := range allSARIFRules {
		rules = append(rules, sarifRule{
			ID:               string(r),
			Name:             string(r),
			ShortDescription: sarifText{Text: ruleDescriptions[r]},
			Help:             sarifText{Text: waiverHelp},
		})
	}

	results := make([]sarifResult, 0, len(res.Findings)+len(res.Waivers)+len(res.OptIns)+len(res.BaselinedFindings))
	for _, f := range res.Findings {
		msg := fmt.Sprintf("%s (%s): %s", ruleDescriptions[f.Rule], f.Status, strings.TrimSpace(f.Snippet))
		if f.Waiver != nil && f.Waiver.Error != "" {
			msg += "; waiver: " + f.Waiver.Error
		}
		results = append(results, sarifResult{
			RuleID:     string(f.Rule),
			Level:      "error",
			Message:    sarifText{Text: msg},
			Locations:  sarifLocations(f),
			Properties: map[string]any{"status": f.Status},
		})
	}
	for _, f := range res.Waivers {
		justification := ""
		if f.Waiver != nil {
			justification = fmt.Sprintf("owner=%s expires=%s reason=%q", f.Waiver.Owner, f.Waiver.Expires, f.Waiver.Reason)
		}
		results = append(results, sarifResult{
			RuleID:       string(f.Rule),
			Level:        "note",
			Message:      sarifText{Text: fmt.Sprintf("%s (waived): %s", ruleDescriptions[f.Rule], strings.TrimSpace(f.Snippet))},
			Locations:    sarifLocations(f),
			Suppressions: []sarifSuppression{{Kind: "inSource", Justification: justification}},
			Properties:   map[string]any{"status": f.Status},
		})
	}

	for _, f := range res.OptIns {
		justification := ""
		if f.Waiver != nil {
			justification = fmt.Sprintf("opt-in env=%s reason=%q", strings.Join(f.Waiver.Env, ","), f.Waiver.Reason)
		}
		results = append(results, sarifResult{
			RuleID:       string(f.Rule),
			Level:        "note",
			Message:      sarifText{Text: fmt.Sprintf("%s (opt-in, runs when configured): %s", ruleDescriptions[f.Rule], strings.TrimSpace(f.Snippet))},
			Locations:    sarifLocations(f),
			Suppressions: []sarifSuppression{{Kind: "inSource", Justification: justification}},
			Properties:   map[string]any{"status": f.Status},
		})
	}

	baselineName := BaselineFileName
	if res.Baseline != "" {
		baselineName = filepath.Base(res.Baseline)
	}
	for _, f := range res.BaselinedFindings {
		results = append(results, sarifResult{
			RuleID:       string(f.Rule),
			Level:        "note",
			Message:      sarifText{Text: fmt.Sprintf("%s (accepted in audit baseline): %s", ruleDescriptions[f.Rule], strings.TrimSpace(f.Snippet))},
			Locations:    sarifLocations(f),
			Suppressions: []sarifSuppression{{Kind: "external", Justification: "accepted as existing debt in " + baselineName}},
			Properties:   map[string]any{"status": f.Status, "baselined": true},
		})
	}
	for _, f := range res.ExpiringWaivers {
		owner, expires := "", ""
		if f.Waiver != nil {
			owner, expires = f.Waiver.Owner, f.Waiver.Expires
		}
		results = append(results, sarifResult{
			RuleID:     string(f.Rule),
			Level:      "warning",
			Message:    sarifText{Text: fmt.Sprintf("Waiver expires soon (%s, owner=%s): %s", expires, owner, strings.TrimSpace(f.Snippet))},
			Locations:  sarifLocations(f),
			Properties: map[string]any{"status": "expiring-waiver", "owner": owner, "expires": expires},
		})
	}

	log := sarifLog{
		Schema:  sarifSchema,
		Version: "2.1.0",
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name:           "qakit audit",
				InformationURI: "https://github.com/marekbrtkwcz/qakit",
				Version:        toolVersion,
				Rules:          rules,
			}},
			Results: results,
		}},
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(log)
}

func sarifLocations(f Finding) []sarifLocation {
	line := f.Line
	if line < 1 {
		line = 1
	}
	return []sarifLocation{{PhysicalLocation: sarifPhysicalLocation{
		ArtifactLocation: sarifArtifactLocation{URI: filepath.ToSlash(f.Path), URIBaseID: "%SRCROOT%"},
		Region:           sarifRegion{StartLine: line},
	}}}
}
