package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

// progressReporter emits notifications/progress for a single request. The zero
// value is not usable: call newProgressReporter, which returns nil when the
// client did not ask for progress (every method tolerates a nil receiver).
type progressReporter struct {
	ctx   context.Context
	sess  *session
	token json.RawMessage

	mu    sync.Mutex
	value float64
	total *float64
}

func newProgressReporter(ctx context.Context, sess *session, token json.RawMessage) *progressReporter {
	if sess == nil || len(token) == 0 || string(token) == "null" {
		return nil
	}
	return &progressReporter{ctx: ctx, sess: sess, token: token}
}

// plan announces how many gate runs to expect and resets progress to zero.
func (p *progressReporter) plan(total int, message string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	t := float64(total)
	p.total = &t
	p.value = 0
	p.emitLocked(0, message)
}

// advance publishes a progress value. Values must increase with every
// notification, so an equal or smaller value is nudged forward instead of being
// sent as-is.
func (p *progressReporter) advance(value float64, message string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if value <= p.value {
		value = p.value + 0.01
	}
	p.value = value
	p.emitLocked(value, message)
}

func (p *progressReporter) emitLocked(value float64, message string) {
	if p.ctx != nil && p.ctx.Err() != nil {
		// MCP: never emit frames for a request after notifications/cancelled.
		return
	}
	params := ProgressParams{
		ProgressToken: p.token,
		Progress:      value,
		Message:       message,
	}
	if p.total != nil {
		total := *p.total
		params.Total = &total
	}
	p.sess.notify("notifications/progress", params)
}

// verifyHooks turns engine verify events into progress notifications, so a
// client sees which gate is running instead of a silent multi-minute call.
func verifyHooks(reporter *progressReporter) engine.VerifyHooks {
	if reporter == nil {
		return engine.VerifyHooks{}
	}
	completed := 0
	return engine.VerifyHooks{
		OnPlan: func(gates []engine.GateCommand, rounds int) {
			reporter.plan(len(gates)*rounds, fmt.Sprintf("running %d gate(s) %d times", len(gates), rounds))
		},
		OnStart: func(gate engine.GateCommand, round int) {
			reporter.advance(float64(completed)+0.5, fmt.Sprintf("gate %s round %d started", gate.Name, round))
		},
		OnFinish: func(run engine.GateRun) {
			if run.Cancelled {
				return
			}
			completed++
			verdict := "passed"
			switch {
			case run.Cancelled:
				verdict = "cancelled"
			case run.TimedOut:
				verdict = "timed out"
			case run.ExitCode != 0:
				verdict = fmt.Sprintf("failed with exit code %d", run.ExitCode)
			}
			reporter.advance(float64(completed), fmt.Sprintf("gate %s round %d %s in %dms", run.Gate, run.Round, verdict, run.DurationMs))
		},
	}
}
