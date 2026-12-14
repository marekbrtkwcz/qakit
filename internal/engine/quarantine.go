package engine

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/engine/verify"
)

// QuarantineEntryInfo is one .qakit.quarantine.json entry with its status
// relative to the requested date.
type QuarantineEntryInfo struct {
	Gate     string `json:"gate"`
	Owner    string `json:"owner"`
	Expires  string `json:"expires"`
	Reason   string `json:"reason"`
	DaysLeft int    `json:"daysLeft"`
	Expired  bool   `json:"expired"`
}

// QuarantineResult is the outcome of a `qakit quarantine` operation.
type QuarantineResult struct {
	Dir     string `json:"dir"`
	Path    string `json:"path,omitempty"`
	Changed bool   `json:"changed"`
	// Dropped lists the gates an operation removed from the file.
	Dropped []string `json:"dropped,omitempty"`
	// FileRemoved reports that the last entry was removed, so the file is gone.
	FileRemoved bool `json:"fileRemoved,omitempty"`
	// Warnings carry non-fatal advice, such as a gate name that matches no gate
	// `qakit verify` would run.
	Warnings []string              `json:"warnings,omitempty"`
	Entries  []QuarantineEntryInfo `json:"entries"`
	MaxDays  int                   `json:"maxDays"`
}

// QuarantineListOptions lists the quarantine entries of dir.
type QuarantineListOptions struct {
	Dir string
	Now time.Time
}

// QuarantineAddOptions quarantines one known-flaky gate until Expires.
type QuarantineAddOptions struct {
	Dir     string
	Gate    string
	Owner   string
	Expires string
	Reason  string
	Now     time.Time
}

// QuarantineRemoveOptions drops one entry by gate name.
type QuarantineRemoveOptions struct {
	Dir  string
	Gate string
	Now  time.Time
}

// QuarantinePruneOptions drops every expired entry.
type QuarantinePruneOptions struct {
	Dir string
	Now time.Time
}

// QuarantineList reports the quarantine entries of dir and their status.
func QuarantineList(opts QuarantineListOptions) (QuarantineResult, error) {
	qf, err := verify.LoadQuarantine(opts.Dir)
	if err != nil {
		return QuarantineResult{}, err
	}
	return newQuarantineResult(opts.Dir, qf, opts.Now), nil
}

// QuarantineAdd appends one entry, rejecting a duplicate gate, a past expiry, a
// horizon beyond verify.MaxQuarantineDays, and a missing owner or reason.
func QuarantineAdd(opts QuarantineAddOptions) (QuarantineResult, error) {
	gate := strings.TrimSpace(opts.Gate)
	owner := strings.TrimSpace(opts.Owner)
	reason := strings.TrimSpace(opts.Reason)
	expires := strings.TrimSpace(opts.Expires)
	if gate == "" {
		return QuarantineResult{}, fmt.Errorf("--gate is required (the verify gate to quarantine, e.g. tests)")
	}
	if owner == "" {
		return QuarantineResult{}, fmt.Errorf("--owner is required so the entry names who will stabilize the gate")
	}
	if reason == "" {
		return QuarantineResult{}, fmt.Errorf("--reason is required so the entry explains the known flakiness")
	}
	if expires == "" {
		return QuarantineResult{}, fmt.Errorf("--expires is required (YYYY-MM-DD, at most %d days ahead)", verify.MaxQuarantineDays)
	}
	exp, perr := time.Parse("2006-01-02", expires)
	if perr != nil {
		return QuarantineResult{}, fmt.Errorf("--expires %q must be a YYYY-MM-DD date", opts.Expires)
	}
	today := quarantineToday(opts.Now)
	if exp.Before(today) {
		return QuarantineResult{}, fmt.Errorf("--expires %s is already in the past; an expired entry fails `qakit verify` immediately", expires)
	}

	qf, err := verify.LoadQuarantine(opts.Dir)
	if err != nil {
		return QuarantineResult{}, err
	}
	for _, e := range qf.Entries {
		if strings.TrimSpace(e.Gate) == gate {
			return QuarantineResult{}, fmt.Errorf("gate %q is already quarantined until %s; run 'qakit quarantine remove --gate %s' first to change it", gate, strings.TrimSpace(e.Expires), gate)
		}
	}
	qf.SchemaVersion = verify.QuarantineSchemaVersion
	qf.Entries = append(qf.Entries, verify.QuarantineEntry{
		Gate:    gate,
		Owner:   owner,
		Expires: exp.Format("2006-01-02"),
		Reason:  reason,
	})
	sort.Slice(qf.Entries, func(i, j int) bool { return qf.Entries[i].Gate < qf.Entries[j].Gate })
	if err := verify.SaveQuarantine(opts.Dir, qf, opts.Now); err != nil {
		return QuarantineResult{}, err
	}

	res := newQuarantineResult(opts.Dir, qf, opts.Now)
	res.Changed = true
	if names, nerr := verify.ConfiguredGateNames(opts.Dir); nerr == nil {
		if len(names) > 0 && !containsString(names, gate) {
			res.Warnings = append(res.Warnings, fmt.Sprintf("gate %q is not among the gates `qakit verify` would run here (%s); the entry has no effect until the name matches", gate, strings.Join(names, ", ")))
		}
	}
	return res, nil
}

// QuarantineRemove drops one entry. Removing the last entry deletes the file so
// the change is visible as a deletion in review.
func QuarantineRemove(opts QuarantineRemoveOptions) (QuarantineResult, error) {
	gate := strings.TrimSpace(opts.Gate)
	if gate == "" {
		return QuarantineResult{}, fmt.Errorf("--gate is required (the quarantined verify gate to release)")
	}
	qf, err := verify.LoadQuarantine(opts.Dir)
	if err != nil {
		return QuarantineResult{}, err
	}
	remaining := make([]verify.QuarantineEntry, 0, len(qf.Entries))
	found := false
	for _, e := range qf.Entries {
		if strings.TrimSpace(e.Gate) == gate {
			found = true
			continue
		}
		remaining = append(remaining, e)
	}
	if !found {
		quarantined := make([]string, 0, len(qf.Entries))
		for _, e := range qf.Entries {
			quarantined = append(quarantined, strings.TrimSpace(e.Gate))
		}
		if len(quarantined) == 0 {
			return QuarantineResult{}, fmt.Errorf("gate %q is not quarantined and no %s exists", gate, verify.QuarantineFileName)
		}
		return QuarantineResult{}, fmt.Errorf("gate %q is not quarantined (current entries: %s)", gate, strings.Join(quarantined, ", "))
	}

	qf.Entries = remaining
	res := newQuarantineResult(opts.Dir, qf, opts.Now)
	res.Changed = true
	res.Dropped = []string{gate}
	if len(remaining) == 0 {
		if derr := verify.DeleteQuarantine(opts.Dir); derr != nil {
			return QuarantineResult{}, derr
		}
		res.FileRemoved = true
		res.Path = ""
		return res, nil
	}
	if serr := verify.SaveQuarantine(opts.Dir, qf, opts.Now); serr != nil {
		return QuarantineResult{}, serr
	}
	return res, nil
}

// QuarantinePrune drops every expired entry, keeping active ones untouched.
func QuarantinePrune(opts QuarantinePruneOptions) (QuarantineResult, error) {
	qf, err := verify.LoadQuarantine(opts.Dir)
	if err != nil {
		return QuarantineResult{}, err
	}
	today := quarantineToday(opts.Now)
	kept := make([]verify.QuarantineEntry, 0, len(qf.Entries))
	var dropped []string
	for _, e := range qf.Entries {
		exp, perr := time.Parse("2006-01-02", strings.TrimSpace(e.Expires))
		if perr == nil && today.After(exp) {
			dropped = append(dropped, strings.TrimSpace(e.Gate))
			continue
		}
		kept = append(kept, e)
	}
	sort.Strings(dropped)

	res := newQuarantineResult(opts.Dir, qf, opts.Now)
	if len(dropped) == 0 {
		return res, nil
	}
	res.Changed = true
	res.Dropped = dropped
	qf.Entries = kept
	if len(kept) == 0 {
		if derr := verify.DeleteQuarantine(opts.Dir); derr != nil {
			return QuarantineResult{}, derr
		}
		res.FileRemoved = true
		res.Path = ""
		res.Entries = []QuarantineEntryInfo{}
		return res, nil
	}
	if serr := verify.SaveQuarantine(opts.Dir, qf, opts.Now); serr != nil {
		return QuarantineResult{}, serr
	}
	res.Entries = describeQuarantineEntries(kept, opts.Now)
	return res, nil
}

func newQuarantineResult(dir string, qf verify.QuarantineFile, now time.Time) QuarantineResult {
	entries := describeQuarantineEntries(qf.Entries, now)
	res := QuarantineResult{
		Dir:     dir,
		Entries: entries,
		MaxDays: verify.MaxQuarantineDays,
	}
	if len(entries) > 0 {
		res.Path = verify.QuarantineFileName
	}
	return res
}

func describeQuarantineEntries(entries []verify.QuarantineEntry, now time.Time) []QuarantineEntryInfo {
	today := quarantineToday(now)
	out := make([]QuarantineEntryInfo, 0, len(entries))
	for _, e := range entries {
		expires := strings.TrimSpace(e.Expires)
		info := QuarantineEntryInfo{
			Gate:    strings.TrimSpace(e.Gate),
			Owner:   strings.TrimSpace(e.Owner),
			Expires: expires,
			Reason:  strings.TrimSpace(e.Reason),
		}
		if exp, err := time.Parse("2006-01-02", expires); err == nil {
			info.DaysLeft = int(exp.Sub(today).Hours() / 24)
			info.Expired = today.After(exp)
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Gate < out[j].Gate })
	return out
}

func quarantineToday(now time.Time) time.Time {
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if strings.TrimSpace(v) == want {
			return true
		}
	}
	return false
}
