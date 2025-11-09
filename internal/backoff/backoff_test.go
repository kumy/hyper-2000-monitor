package backoff

import (
	"context"
	"testing"
	"time"

	"github.com/kumy/zendure-monitor/internal/config"
)

func TestDurationMonotonic(t *testing.T) {
	cfg := config.BackoffConfig{Initial: time.Second, Multiplier: 2, Max: 10 * time.Second, Jitter: false}
	m := New(cfg)
	expected := []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 10 * time.Second}
	for i, want := range expected {
		got := m.Duration(i)
		if got != want {
			t.Fatalf("attempt %d: want %v got %v", i, want, got)
		}
	}
}

func TestWaitRespectsContext(t *testing.T) {
	cfg := config.BackoffConfig{Initial: 100 * time.Millisecond, Multiplier: 2, Max: time.Second, Jitter: false}
	m := New(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	if err := m.Wait(ctx, 2); err == nil {
		t.Fatal("expected context error")
	}
}
