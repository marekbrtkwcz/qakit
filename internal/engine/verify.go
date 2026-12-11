package engine

import (
	"io"

	"github.com/marekbrtkwcz/qakit/internal/engine/verify"
)

// Type aliases preserving the public engine API while the implementation lives
// in internal/engine/verify.
type (
	GateCommand   = verify.GateCommand
	VerifyOptions = verify.Options
	VerifyHooks   = verify.Hooks
	GateRun       = verify.GateRun
	VerifyResult  = verify.Result
)

// Verify runs the active preset's quality gates twice in a row ("green twice")
// and reports every gate execution.
func Verify(opts VerifyOptions) (VerifyResult, error) {
	return verify.Run(opts)
}

// WriteJUnit renders a verify run as JUnit XML.
func WriteJUnit(w io.Writer, res VerifyResult) error {
	return verify.WriteJUnit(w, res)
}

// WriteSARIF renders a verify run as SARIF 2.1.0 JSON.
func WriteSARIF(w io.Writer, res VerifyResult, toolVersion string) error {
	return verify.WriteSARIF(w, res, toolVersion)
}
