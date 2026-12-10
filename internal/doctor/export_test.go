package doctor

// Real probe implementations, exposed to the external test package (which can
// import internal/mcp without an import cycle).
var (
	DefaultProbeVersion     = defaultProbeVersion
	DefaultProbeMCP         = defaultProbeMCP
	ProbeVersionWithTimeout = probeVersionWithTimeout
	ProbeMCPWithTimeout     = probeMCPWithTimeout
)
