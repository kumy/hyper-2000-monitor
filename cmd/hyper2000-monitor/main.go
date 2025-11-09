package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/kumy/zendure-monitor/internal/app"
	"github.com/kumy/zendure-monitor/internal/config"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--help" || os.Args[1] == "-h" || os.Args[1] == "help") {
		printHelp()
		os.Exit(0)
	}

	cfg, err := config.Load()
	if err != nil {
		fatal("load config", err)
	}

	logger := newLogger(cfg.Logging.Level)

	application, err := app.New(cfg, logger)
	if err != nil {
		fatal("initialise app", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := application.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("application stopped with error", slog.Any("error", err))
		os.Exit(1)
	}

	logger.Info("shutdown complete")
}

func fatal(action string, err error) {
	slog.New(slog.NewTextHandler(os.Stderr, nil)).Error("fatal", slog.String("action", action), slog.Any("error", err))
	os.Exit(1)
}

func newLogger(level string) *slog.Logger {
	handlerOpts := &slog.HandlerOptions{Level: parseLevel(level)}
	return slog.New(slog.NewTextHandler(os.Stdout, handlerOpts))
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	case "info", "":
		return slog.LevelInfo
	default:
		return slog.LevelInfo
	}
}

func printHelp() {
	help := `hyper2000-monitor: Monitor a Hyper 2000 battery via MQTT and OpenWrt

Usage:
  hyper2000-monitor [--help|-h]

Configuration is via environment variables or a YAML config file. Environment variables take precedence.

Key environment variables (or config file fields):

  DEVICE_MAC                MAC address of the device to monitor (required)
  MQTT_BROKER_HOST          MQTT broker host
  MQTT_BROKER_PORT          MQTT broker port
  MQTT_CLIENT_ID            MQTT client ID
  MQTT_USERNAME             MQTT username
  MQTT_PASSWORD             MQTT password (or MQTT_PASSWORD_FILE for file-based secret)
  MQTT_TOPICS               Comma-separated MQTT topics (wildcards allowed)
  MQTT_QOS                  MQTT QoS (0, 1, or 2)
  THRESHOLD_SECONDS         Timeout in seconds before checking OpenWrt
  CHECK_INTERVAL_SECONDS    How often to check for staleness
  OPENWRT_HOST              OpenWrt router host
  OPENWRT_PORT              OpenWrt HTTP/ubus port
  OPENWRT_USERNAME          OpenWrt username
  OPENWRT_PASSWORD          OpenWrt password (or OPENWRT_PASSWORD_FILE)
  OPENWRT_WIFI_IFACE        OpenWrt WiFi interface (e.g., phy0-ap0)
  OPENWRT_RPC_PATH          OpenWrt ubus path (default: /ubus)
  OPENWRT_SSH_KEY_PATH      If set, run OpenWrt commands via SSH using this private key
  OPENWRT_SSH_USER          SSH user (default: root)
  OPENWRT_SSH_PORT          SSH port (default: 22)
  LOG_LEVEL                 Log level (debug, info, warn, error)

See configs/config.example.yaml for a full example.
`
	os.Stdout.WriteString(help)
}
