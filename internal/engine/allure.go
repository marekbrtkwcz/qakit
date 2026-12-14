package engine

import (
	"bytes"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Allure 2 result-file schema (allure-results/<uuid>-result.json), the
// interchange format the Allure CLI turns into an HTML report
// (`allure serve <dir>` / `allure generate <dir>`).
type allureResult struct {
	UUID          string              `json:"uuid"`
	HistoryID     string              `json:"historyId"`
	Name          string              `json:"name"`
	FullName      string              `json:"fullName"`
	Status        string              `json:"status"` // passed | failed | skipped
	StatusDetails *allureStatusDetail `json:"statusDetails,omitempty"`
	Stage         string              `json:"stage"`
	Start         int64               `json:"start"`
	Stop          int64               `json:"stop"`
	Labels        []allureLabel       `json:"labels"`
}

type allureStatusDetail struct {
	Message string `json:"message,omitempty"`
	Flaky   bool   `json:"flaky,omitempty"`
}

type allureLabel struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// WriteAllureResults parses the given JUnit XML files (same inputs as
// `report --junit`) and writes one Allure 2 result file per unique test case
// into outDir, ready for `allure serve`/`allure generate`. A case that both
// passed and failed across the input runs is exported as failed with
// statusDetails.flaky=true and a "flaky" label. Returns the number of result
// files written.
func WriteAllureResults(junitPaths []string, outDir string) (int, error) {
	files, err := expandJUnitPaths(junitPaths)
	if err != nil {
		return 0, err
	}
	if len(files) == 0 {
		return 0, fmt.Errorf("no JUnit XML files found in %v", junitPaths)
	}

	type acc struct {
		className string
		name      string
		passes    int
		failures  int
		skips     int
		maxSec    float64
		lastErr   string
		// startMs is the owning testsuite's timestamp in epoch millis
		// (0 when the JUnit file carries no usable timestamp).
		startMs int64
	}
	byID := map[string]*acc{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return 0, fmt.Errorf("read JUnit XML %s: %w", f, err)
		}
		cases, err := parseJUnitBytes(raw)
		if err != nil {
			return 0, fmt.Errorf("parse JUnit XML %s: %w", f, err)
		}
		for _, tc := range cases {
			id := formatTestCaseID(tc.ClassName, tc.Name)
			a := byID[id]
			if a == nil {
				a = &acc{className: tc.ClassName, name: tc.Name}
				byID[id] = a
			}
			dur := parseDurationSec(tc.Time)
			if dur > a.maxSec {
				a.maxSec = dur
			}
			if ms := parseJUnitTimestampMs(tc.SuiteTimestamp); ms > a.startMs {
				a.startMs = ms
			}
			switch {
			case tc.Skipped != nil:
				a.skips++
			case tc.Failure != nil || tc.Error != nil:
				a.failures++
				if tc.Failure != nil {
					a.lastErr = firstNonEmpty(tc.Failure.Message, tc.Failure.Body)
				} else {
					a.lastErr = firstNonEmpty(tc.Error.Message, tc.Error.Body)
				}
			default:
				a.passes++
			}
		}
	}
	if len(byID) == 0 {
		return 0, fmt.Errorf("no test cases found in the JUnit XML input %v", junitPaths)
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return 0, fmt.Errorf("create Allure results dir %s: %w", outDir, err)
	}

	// Deterministic order so repeated exports diff cleanly.
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	written := 0
	for _, id := range ids {
		a := byID[id]
		fullName := id
		status := "passed"
		flaky := a.passes > 0 && a.failures > 0
		switch {
		case a.failures > 0:
			status = "failed"
		case a.passes == 0 && a.skips > 0:
			status = "skipped"
		}

		// Allure convention: historyId is the md5 of fullName; the uuid is
		// derived from the content so re-exports are stable, not random.
		historyID := md5.Sum([]byte(fullName))
		uuidHash := sha256.Sum256([]byte(fullName + "\x00" + status + "\x00" + fmt.Sprint(a.maxSec)))
		durMs := int64(a.maxSec * 1000)
		startMs := a.startMs
		stopMs := durMs
		if startMs > 0 {
			// Real wall-clock placement when the suite carried a timestamp.
			stopMs = startMs + durMs
		}

		res := allureResult{
			UUID:      hex.EncodeToString(uuidHash[:]),
			HistoryID: hex.EncodeToString(historyID[:]),
			Name:      a.name,
			FullName:  fullName,
			Status:    status,
			Stage:     "finished",
			Start:     startMs,
			Stop:      stopMs,
			Labels: []allureLabel{
				{Name: "suite", Value: a.className},
				{Name: "testClass", Value: a.className},
			},
		}
		if a.lastErr != "" || flaky {
			res.StatusDetails = &allureStatusDetail{Message: truncateJUnitErr(a.lastErr, 1000), Flaky: flaky}
		}
		if flaky {
			res.Labels = append(res.Labels, allureLabel{Name: "flaky", Value: "true"})
		}

		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false) // keep ">" readable in fullName
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return written, fmt.Errorf("marshal Allure result for %s: %w", id, err)
		}
		name := res.UUID + "-result.json"
		if err := os.WriteFile(filepath.Join(outDir, name), buf.Bytes(), 0o644); err != nil {
			return written, fmt.Errorf("write Allure result %s: %w", name, err)
		}
		written++
	}
	return written, nil
}

// parseJUnitTimestampMs converts a JUnit testsuite timestamp attr to epoch
// millis. Returns 0 when empty or unparseable (callers fall back to a
// duration-only timeline). Zone-less timestamps are read as UTC.
func parseJUnitTimestampMs(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.999", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}
