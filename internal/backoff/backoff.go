package backoff

import (
	"context"
	"math"
	"math/rand/v2"
	"time"

	"github.com/kumy/zendure-monitor/internal/config"
)

// Manager computes exponential backoff delays.
type Manager struct {
	cfg config.BackoffConfig
}

// New creates a new Manager.
func New(cfg config.BackoffConfig) Manager {
	return Manager{cfg: cfg}
}

// Duration returns the backoff duration for the given attempt (0-based).
func (m Manager) Duration(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	multiplier := math.Pow(m.cfg.Multiplier, float64(attempt))
	delay := time.Duration(float64(m.cfg.Initial) * multiplier)
	if delay > m.cfg.Max {
		delay = m.cfg.Max
	}
	if m.cfg.Jitter {
		jitter := rand.Float64() * float64(delay) * 0.2 // up to 20% jitter
		delay = time.Duration(float64(delay) - (float64(delay) * 0.1) + jitter)
		if delay < m.cfg.Initial {
			delay = m.cfg.Initial
		}
	}
	return delay
}

// Wait sleeps for the duration associated with the attempt or returns if the context is cancelled.
func (m Manager) Wait(ctx context.Context, attempt int) error {
	d := m.Duration(attempt)
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
