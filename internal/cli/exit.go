package cli

import "errors"

// ExitCodeDrift is returned when `qakit status` reports drift.
const ExitCodeDrift = 2

// ExitCodeConflicts is returned when a mutating command (`qakit init`, `qakit sync`,
// `qakit add`, `qakit remove`) skips managed files because of local edits or
// pre-existing foreign files.
const ExitCodeConflicts = 3

// ExitCodeVerifyFailed is returned when `qakit verify` reports a failing gate.
const ExitCodeVerifyFailed = 4

// ExitCodeVerifyCancelled is returned when `qakit verify` is cancelled via
// Ctrl-C/SIGTERM (128 + SIGINT by convention), distinct from a failing gate.
const ExitCodeVerifyCancelled = 130

// ExitCodeMutationLow is returned when `qakit mutation run` finishes below the
// --threshold mutation score.
const ExitCodeMutationLow = 5

// ExitError wraps an error with a dedicated process exit code so CI scripts
// can distinguish drift (2) and conflicts (3) from runtime errors (1).
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}
func (e *ExitError) Unwrap() error { return e.Err }

func exitError(code int, err error) error {
	return &ExitError{Code: code, Err: err}
}

// ExitCodeOf returns the process exit code for a command error:
// 0 for nil, 2 for drift, 3 for conflicts, 4 for a failing verify, 130 for a
// cancelled verify, 1 for any other error.
func ExitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var ec *ExitError
	if errors.As(err, &ec) {
		return ec.Code
	}
	return 1
}
