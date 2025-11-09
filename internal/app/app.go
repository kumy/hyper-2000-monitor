package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kumy/zendure-monitor/internal/config"
	"github.com/kumy/zendure-monitor/internal/monitor"
	mqttclient "github.com/kumy/zendure-monitor/internal/mqtt"
	"github.com/kumy/zendure-monitor/internal/openwrt"
)

// App wires all components together.
type App struct {
	cfg     config.Config
	logger  *slog.Logger
	mqtt    *mqttclient.Client
	monitor *monitor.Monitor
	openwrt *openwrt.Client

	lastSeen   atomic.Int64
	lastAction atomic.Int64
}

// New creates a new application instance.
func New(cfg *config.Config, logger *slog.Logger) (*App, error) {
	ow, err := openwrt.NewClient(cfg.OpenWRT)
	if err != nil {
		return nil, err
	}

	app := &App{cfg: *cfg, logger: logger, openwrt: ow}

	mqttHandler := app.handleMQTTMessage
	mqttClient, err := mqttclient.New(cfg.MQTT, cfg.Backoff, mqttHandler, logger)
	if err != nil {
		return nil, err
	}
	app.mqtt = mqttClient

	mon := monitor.New(cfg.Monitor.Threshold, cfg.Monitor.CheckInterval, app.lastSeenTime, app.onThresholdExceeded, logger)
	app.monitor = mon

	return app, nil
}

// Run starts the monitor and MQTT client; it blocks until the context is cancelled or a fatal error occurs.
func (a *App) Run(ctx context.Context) error {
	a.lastSeen.Store(time.Now().UnixNano())
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		a.monitor.Run(ctx)
	}()

	err := a.mqtt.Run(ctx)
	cancel()
	wg.Wait()

	if err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

func (a *App) handleMQTTMessage(topic string, _ []byte, received time.Time) {
	a.lastSeen.Store(received.UnixNano())
	a.lastAction.Store(0)
	if a.logger != nil {
		a.logger.Debug("mqtt message received", slog.String("topic", topic), slog.Time("received", received))
	}
}

func (a *App) lastSeenTime() time.Time {
	ts := a.lastSeen.Load()
	if ts == 0 {
		return time.Time{}
	}
	return time.Unix(0, ts)
}

func (a *App) onThresholdExceeded(ctx context.Context, last time.Time) {
	if !a.shouldAct(last) {
		return
	}
	deviceMAC := strings.ToLower(a.cfg.Device.MAC)
	if a.logger != nil {
		a.logger.Warn("threshold exceeded; checking openwrt", slog.String("device_mac", deviceMAC), slog.Time("last_seen", last))
	}
	macs, err := a.openwrt.AssociatedClients(ctx)
	if err != nil {
		if a.logger != nil {
			a.logger.Error("failed to query associated clients", slog.Any("error", err))
		}
		a.recordAction()
		return
	}

	connected := false
	for _, mac := range macs {
		if strings.EqualFold(mac, deviceMAC) {
			connected = true
			break
		}
	}

	if !connected {
		if a.logger != nil {
			a.logger.Info("device not associated; nothing to do", slog.String("device_mac", deviceMAC))
		}
		a.recordAction()
		return
	}

	if err := a.openwrt.DisconnectClient(ctx, deviceMAC); err != nil {
		if a.logger != nil {
			a.logger.Error("failed to disconnect device", slog.Any("error", err), slog.String("device_mac", deviceMAC))
		}
	} else if a.logger != nil {
		a.logger.Warn("device disconnected", slog.String("device_mac", deviceMAC))
	}
	a.recordAction()
}

func (a *App) shouldAct(last time.Time) bool {
	actionTS := a.lastAction.Load()
	if actionTS == 0 {
		return true
	}
	actionTime := time.Unix(0, actionTS)
	// Avoid repeated attempts until a new message updates lastSeen.
	return actionTime.Before(last)
}

func (a *App) recordAction() {
	a.lastAction.Store(time.Now().UnixNano())
}
