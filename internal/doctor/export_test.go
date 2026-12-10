package doctor

import (
	"testing"
	"time"
)

// Real probe implementations, exposed to the external test package (which can
// import internal/mcp without an import cycle).
var (
	DefaultProbeVersion = defaultProbeVersion
	DefaultProbeMCP     = defaultProbeMCP
)

// SetProbeTimeout overrides the probe timeout for the duration of the test.
func SetProbeTimeout(t *testing.T, d time.Duration) {
	t.Helper()
	orig := probeTimeout
	t.Cleanup(func() { probeTimeout = orig })
	probeTimeout = d
}
