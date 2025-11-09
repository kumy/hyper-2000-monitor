package monitor

import (
	"context"
	"time"

	"log/slog"
)

// LastFunc returns the last timestamp of interest.
type LastFunc func() time.Time

// Action is invoked when the threshold is exceeded.
type Action func(ctx context.Context, last time.Time)

// Monitor periodically evaluates last seen times.
type Monitor struct {
	threshold time.Duration
	interval  time.Duration
	last      LastFunc
	action    Action
	logger    *slog.Logger
}

// New creates a monitor.
func New(threshold, interval time.Duration, last LastFunc, action Action, logger *slog.Logger) *Monitor {
	return &Monitor{
		threshold: threshold,
		interval:  interval,
		last:      last,
		action:    action,
		logger:    logger,
	}
}

// Run starts the monitor loop until the context is cancelled.
func (m *Monitor) Run(ctx context.Context) {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.evaluate(ctx)
		}
	}
}

func (m *Monitor) evaluate(ctx context.Context) {
	if m.last == nil || m.action == nil {
		return
	}
	last := m.last()
	if last.IsZero() {
		return
	}
	if time.Since(last) < m.threshold {
		return
	}
	if m.logger != nil {
		m.logger.Warn("no mqtt message within threshold", "last_seen", last, "threshold", m.threshold)
	}
	m.action(ctx, last)
}
