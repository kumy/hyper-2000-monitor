package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DEVICE_MAC", "AA:BB")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.MQTT.BrokerHost != "localhost" {
		t.Fatalf("unexpected broker host: %s", cfg.MQTT.BrokerHost)
	}
	if cfg.Monitor.Threshold <= 0 {
		t.Fatal("threshold should be set")
	}
}

func TestEnvOverridesConfigFile(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	content := []byte("device:\n  mac: 11:22\nmonitor:\n  threshold: 30s\n")
	if err := os.WriteFile(configPath, content, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	secretPath := filepath.Join(dir, "mqtt_password")
	if err := os.WriteFile(secretPath, []byte("from-file"), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	t.Setenv("HYPER2000_CONFIG_FILE", configPath)
	t.Setenv("DEVICE_MAC", "AA:BB:CC:DD:EE:FF")
	t.Setenv("THRESHOLD_SECONDS", "120")
	t.Setenv("MQTT_PASSWORD_FILE", secretPath)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Device.MAC != "AA:BB:CC:DD:EE:FF" {
		t.Fatalf("env value should override config file, got %s", cfg.Device.MAC)
	}
	if cfg.Monitor.Threshold != 120*time.Second {
		t.Fatalf("expected threshold override, got %v", cfg.Monitor.Threshold)
	}
	if cfg.MQTT.Password != "from-file" {
		t.Fatalf("expected password from file, got %q", cfg.MQTT.Password)
	}
}
