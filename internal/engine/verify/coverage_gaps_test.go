package verify

import (
	"bytes"
	"testing"
	"time"
)

// CP-09: flush forwards a trailing line without a newline exactly once.
func TestLineStreamerFlushEmitsTrailingLine(t *testing.T) {
	var lines []string
	s := newLineStreamer("g", 1, Hooks{OnOutput: func(gate string, round int, line string) {
		if gate != "g" || round != 1 {
			t.Errorf("unexpected gate/round %q/%d", gate, round)
		}
		lines = append(lines, line)
	}})

	if _, err := s.Write([]byte("a\r\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if _, err := s.Write([]byte("tail")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	s.flush()
	s.flush() // second flush must be a no-op

	if len(lines) != 2 || lines[0] != "a" || lines[1] != "tail" {
		t.Fatalf("lines = %q, want [a tail]", lines)
	}
	if got := string(s.Bytes()); got != "a\r\ntail" {
		t.Fatalf("Bytes() = %q, want raw tail", got)
	}
}

// CP-09: without an OnOutput hook Write still reports the full length and
// flush does nothing.
func TestLineStreamerNilHook(t *testing.T) {
	s := newLineStreamer("g", 1, Hooks{})
	n, err := s.Write([]byte("no newline"))
	if err != nil || n != len("no newline") {
		t.Fatalf("Write = (%d, %v), want (%d, nil)", n, err, len("no newline"))
	}
	s.flush()
	if len(s.pending) != 0 {
		t.Fatalf("pending = %q, want empty with nil hook", s.pending)
	}
}

// NB-05: a single write larger than the limit keeps exactly the last bytes.
func TestLineStreamerSingleOversizedWriteKeepsTail(t *testing.T) {
	s := newLineStreamer("g", 1, Hooks{})
	big := append(bytes.Repeat([]byte("x"), streamerBufLimit), []byte("END")...)
	if _, err := s.Write(big); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got := s.Bytes()
	if len(got) != streamerBufLimit || !bytes.HasSuffix(got, []byte("END")) || !s.truncated {
		t.Fatalf("len=%d truncated=%v suffixEND=%v, want len=%d truncated suffix",
			len(got), s.truncated, bytes.HasSuffix(got, []byte("END")), streamerBufLimit)
	}
}

// NB-06: QAKIT_VERIFY_TIMEOUT accepts Go durations and bare seconds.
func TestGateTimeoutParsing(t *testing.T) {
	tests := []struct {
		name    string
		env     string
		want    time.Duration
		wantErr bool
	}{
		{name: "unset", env: "", want: defaultGateTimeout},
		{name: "duration", env: "45s", want: 45 * time.Second},
		{name: "bare seconds", env: "90", want: 90 * time.Second},
		{name: "padded", env: "  2m ", want: 2 * time.Minute},
		{name: "invalid", env: "soon", wantErr: true},
		{name: "zero", env: "0", wantErr: true},
		{name: "negative", env: "-5s", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("QAKIT_VERIFY_TIMEOUT", tt.env)
			got, err := gateTimeout()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("gateTimeout(%q) = %v, want error", tt.env, got)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("gateTimeout(%q) = (%v, %v), want (%v, nil)", tt.env, got, err, tt.want)
			}
		})
	}
}
