package verify

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// streamerBufLimit bounds the in-memory tail retained by lineStreamer so a
// noisy gate cannot exhaust memory in long-lived processes (e.g. `qakit mcp`).
const streamerBufLimit = verifyOutputTail * 2

// pendingLimit bounds the unconsumed pending buffer: a gate that emits
// megabytes without a newline must not grow it without bound.
const pendingLimit = 64 * 1024

// lineStreamer buffers a bounded tail of a gate's output while forwarding
// complete lines to VerifyHooks.OnOutput, so callers can show progress live.
type lineStreamer struct {
	buf       bytes.Buffer
	truncated bool
	pending   []byte
	gate      string
	round     int
	hooks     Hooks
}

func newLineStreamer(gate string, round int, hooks Hooks) *lineStreamer {
	return &lineStreamer{gate: gate, round: round, hooks: hooks}
}

func (s *lineStreamer) appendTail(p []byte) {
	if len(p) >= streamerBufLimit {
		if len(p) > streamerBufLimit || s.buf.Len() > 0 {
			s.truncated = true
		}
		s.buf.Reset()
		s.buf.Write(p[len(p)-streamerBufLimit:])
		return
	}
	if s.buf.Len()+len(p) > streamerBufLimit {
		excess := s.buf.Len() + len(p) - streamerBufLimit
		keep := append([]byte(nil), s.buf.Bytes()[excess:]...)
		s.buf.Reset()
		s.buf.Write(keep)
		s.truncated = true
	}
	s.buf.Write(p)
}

func (s *lineStreamer) Write(p []byte) (int, error) {
	s.appendTail(p)
	if s.hooks.OnOutput == nil {
		return len(p), nil
	}
	s.pending = append(s.pending, p...)
	for {
		idx := bytes.IndexByte(s.pending, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimRight(string(s.pending[:idx]), "\r")
		s.pending = s.pending[idx+1:]
		s.hooks.OnOutput(s.gate, s.round, line)
	}
	// Bound the pending buffer AFTER line splitting: a single Write larger
	// than the limit with multiple complete lines must not drop them.
	if len(s.pending) > pendingLimit {
		trimmed := trimLeftUTF8(string(s.pending[len(s.pending)-pendingLimit:]))
		s.pending = []byte(trimmed)
	}
	return len(p), nil
}

// flush emits a trailing line that never got its newline.
func (s *lineStreamer) flush() {
	if s.hooks.OnOutput != nil && len(s.pending) > 0 {
		s.hooks.OnOutput(s.gate, s.round, strings.TrimRight(string(s.pending), "\r"))
		s.pending = nil
	}
}

func (s *lineStreamer) Bytes() []byte { return s.buf.Bytes() }

// trimLeftUTF8 drops leading UTF-8 continuation bytes left over after slicing
// the tail of a byte buffer so JSON/JUnit/SARIF output stays valid UTF-8.
func trimLeftUTF8(s string) string {
	for len(s) > 0 && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return s
}
