package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config aggregates all runtime configuration for the monitor.
type Config struct {
	MQTT    MQTTConfig    `yaml:"mqtt"`
	Monitor MonitorConfig `yaml:"monitor"`
	Device  DeviceConfig  `yaml:"device"`
	OpenWRT OpenWRTConfig `yaml:"openwrt"`
	Backoff BackoffConfig `yaml:"backoff"`
	Logging LoggingConfig `yaml:"logging"`

	// SourceConfigFile captures the path of the loaded config file for reference.
	SourceConfigFile string `yaml:"-"`
}

// MQTTConfig controls broker connectivity.
type MQTTConfig struct {
	BrokerHost string   `yaml:"broker_host"`
	BrokerPort int      `yaml:"broker_port"`
	ClientID   string   `yaml:"client_id"`
	Username   string   `yaml:"username"`
	Password   string   `yaml:"password"`
	Topics     []string `yaml:"topics"`
	QOS        int      `yaml:"qos"`
}

// MonitorConfig controls timeout behaviour.
type MonitorConfig struct {
	Threshold     time.Duration `yaml:"threshold"`
	CheckInterval time.Duration `yaml:"check_interval"`
}

// DeviceConfig describes the monitored device.
type DeviceConfig struct {
	MAC string `yaml:"mac"`
}

// OpenWRTConfig describes how to reach the OpenWrt router.
type OpenWRTConfig struct {
	Host          string `yaml:"host"`
	WifiInterface string `yaml:"wifi_interface"`
	SSHKeyPath    string `yaml:"ssh_key_path"`
	SSHUser       string `yaml:"ssh_user"`
	SSHPort       int    `yaml:"ssh_port"`
}

// BackoffConfig configures exponential backoff for reconnect attempts.
type BackoffConfig struct {
	Initial    time.Duration `yaml:"initial"`
	Multiplier float64       `yaml:"multiplier"`
	Max        time.Duration `yaml:"max"`
	Jitter     bool          `yaml:"jitter"`
}

// LoggingConfig controls logging output.
type LoggingConfig struct {
	Level string `yaml:"level"`
}

// Load reads configuration from the optional file and the current environment.
// Environment variables take precedence over config file values.
func Load() (*Config, error) {
	cfg := defaultConfig()

	configPath, _ := os.LookupEnv("HYPER2000_CONFIG_FILE")
	if configPath == "" {
		if defaultPath, ok := DefaultConfigFile(); ok {
			configPath = defaultPath
		}
	}
	if configPath != "" {
		if err := applyConfigFile(configPath, cfg); err != nil {
			return nil, err
		}
		cfg.SourceConfigFile = configPath
	}

	if err := applyEnvOverrides(cfg); err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func defaultConfig() *Config {
	return &Config{
		MQTT: MQTTConfig{
			BrokerHost: "localhost",
			BrokerPort: 1883,
			ClientID:   "hyper2000-monitor",
			Topics:     []string{"hyper2000/#"},
			QOS:        1,
		},
		Monitor: MonitorConfig{
			Threshold:     3 * time.Minute,
			CheckInterval: 1 * time.Minute,
		},
		Device: DeviceConfig{},
		OpenWRT: OpenWRTConfig{
			Host:          "",
			WifiInterface: "phy0-ap0",
			SSHUser:       "root",
			SSHPort:       22,
		},
		Backoff: BackoffConfig{
			Initial:    time.Second,
			Multiplier: 2.0,
			Max:        5 * time.Minute,
			Jitter:     true,
		},
		Logging: LoggingConfig{
			Level: "info",
		},
	}
}

func applyConfigFile(path string, cfg *Config) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config file: %w", err)
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return fmt.Errorf("parse config file: %w", err)
	}
	return nil
}

func applyEnvOverrides(cfg *Config) error {
	if v, ok, err := envWithFile("MQTT_BROKER_HOST"); err != nil {
		return err
	} else if ok {
		cfg.MQTT.BrokerHost = v
	}
	if v, ok, err := envWithFile("MQTT_BROKER_PORT"); err != nil {
		return err
	} else if ok {
		port, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid MQTT_BROKER_PORT: %w", err)
		}
		cfg.MQTT.BrokerPort = port
	}
	if v, ok, err := envWithFile("MQTT_CLIENT_ID"); err != nil {
		return err
	} else if ok {
		cfg.MQTT.ClientID = v
	}
	if v, ok, err := envWithFile("MQTT_USERNAME"); err != nil {
		return err
	} else if ok {
		cfg.MQTT.Username = v
	}
	if v, ok, err := envWithFile("MQTT_PASSWORD"); err != nil {
		return err
	} else if ok {
		cfg.MQTT.Password = v
	}
	if v, ok, err := envWithFile("MQTT_TOPICS"); err != nil {
		return err
	} else if ok {
		cfg.MQTT.Topics = splitAndTrim(v, ",")
	}
	if v, ok, err := envWithFile("MQTT_QOS"); err != nil {
		return err
	} else if ok {
		qos, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid MQTT_QOS: %w", err)
		}
		cfg.MQTT.QOS = qos
	}

	if v, ok, err := envWithFile("DEVICE_MAC"); err != nil {
		return err
	} else if ok {
		cfg.Device.MAC = v
	}

	if v, ok, err := envWithFile("THRESHOLD_SECONDS"); err != nil {
		return err
	} else if ok {
		secs, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid THRESHOLD_SECONDS: %w", err)
		}
		cfg.Monitor.Threshold = time.Duration(secs) * time.Second
	}

	if v, ok, err := envWithFile("CHECK_INTERVAL_SECONDS"); err != nil {
		return err
	} else if ok {
		secs, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid CHECK_INTERVAL_SECONDS: %w", err)
		}
		cfg.Monitor.CheckInterval = time.Duration(secs) * time.Second
	}

	if v, ok, err := envWithFile("OPENWRT_HOST"); err != nil {
		return err
	} else if ok {
		cfg.OpenWRT.Host = v
	}
	if v, ok, err := envWithFile("OPENWRT_WIFI_IFACE"); err != nil {
		return err
	} else if ok {
		cfg.OpenWRT.WifiInterface = v
	}
	if v, ok, err := envWithFile("OPENWRT_SSH_KEY_PATH"); err != nil {
		return err
	} else if ok {
		cfg.OpenWRT.SSHKeyPath = v
	}
	if v, ok, err := envWithFile("OPENWRT_SSH_USER"); err != nil {
		return err
	} else if ok {
		cfg.OpenWRT.SSHUser = v
	}
	if v, ok, err := envWithFile("OPENWRT_SSH_PORT"); err != nil {
		return err
	} else if ok {
		port, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid OPENWRT_SSH_PORT: %w", err)
		}
		cfg.OpenWRT.SSHPort = port
	}

	if v, ok, err := envWithFile("BACKOFF_INITIAL_MS"); err != nil {
		return err
	} else if ok {
		ms, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid BACKOFF_INITIAL_MS: %w", err)
		}
		cfg.Backoff.Initial = time.Duration(ms) * time.Millisecond
	}
	if v, ok, err := envWithFile("BACKOFF_MULTIPLIER"); err != nil {
		return err
	} else if ok {
		mult, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return fmt.Errorf("invalid BACKOFF_MULTIPLIER: %w", err)
		}
		cfg.Backoff.Multiplier = mult
	}
	if v, ok, err := envWithFile("BACKOFF_MAX_MS"); err != nil {
		return err
	} else if ok {
		ms, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid BACKOFF_MAX_MS: %w", err)
		}
		cfg.Backoff.Max = time.Duration(ms) * time.Millisecond
	}
	if v, ok, err := envWithFile("BACKOFF_JITTER"); err != nil {
		return err
	} else if ok {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("invalid BACKOFF_JITTER: %w", err)
		}
		cfg.Backoff.Jitter = b
	}

	if v, ok, err := envWithFile("LOG_LEVEL"); err != nil {
		return err
	} else if ok {
		cfg.Logging.Level = v
	}

	return nil
}

func envWithFile(key string) (string, bool, error) {
	if filePath, ok := os.LookupEnv(key + "_FILE"); ok {
		data, err := os.ReadFile(filePath)
		if err != nil {
			return "", false, fmt.Errorf("read %s_FILE: %w", key, err)
		}
		return strings.TrimSpace(string(data)), true, nil
	}
	if val, ok := os.LookupEnv(key); ok {
		return val, true, nil
	}
	return "", false, nil
}

func splitAndTrim(input, sep string) []string {
	parts := strings.Split(input, sep)
	var cleaned []string
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	return cleaned
}

// Validate ensures all required config entries are present.
func (c *Config) Validate() error {
	if c.Device.MAC == "" {
		return errors.New("device MAC must be provided")
	}
	if c.MQTT.BrokerHost == "" {
		return errors.New("MQTT broker host must be provided")
	}
	if c.MQTT.ClientID == "" {
		return errors.New("MQTT client ID must be provided")
	}
	if len(c.MQTT.Topics) == 0 {
		return errors.New("at least one MQTT topic must be configured")
	}
	if c.MQTT.BrokerPort <= 0 {
		return errors.New("MQTT broker port must be positive")
	}
	if c.MQTT.QOS < 0 || c.MQTT.QOS > 2 {
		return errors.New("MQTT QOS must be between 0 and 2")
	}
	if c.Monitor.Threshold <= 0 {
		return errors.New("monitor threshold must be positive")
	}
	if c.Monitor.CheckInterval <= 0 {
		return errors.New("monitor check interval must be positive")
	}
	if c.OpenWRT.WifiInterface == "" {
		return errors.New("OpenWrt WiFi interface must be provided")
	}
	if c.Backoff.Initial <= 0 {
		return errors.New("backoff initial delay must be positive")
	}
	if c.Backoff.Multiplier < 1 {
		return errors.New("backoff multiplier must be >= 1")
	}
	if c.Backoff.Max < c.Backoff.Initial {
		return errors.New("backoff max must be >= initial")
	}
	return nil
}

// DefaultConfigFile returns the default config file location, if present.
func DefaultConfigFile() (string, bool) {
	candidates := []string{
		"./hyper2000-monitor.yaml",
		"./config.yaml",
		"./configs/config.yaml",
		"./configs/config.yml",
		"./configs/hyper2000-monitor.yaml",
		"/etc/config/hyper2000-monitor.yaml",
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, true
		}
	}
	return "", false
}

// WriteExample writes an example config file to the provided writer.
func WriteExample(path string) error {
	example := Config{
		MQTT: MQTTConfig{
			BrokerHost: "mqtt-broker",
			BrokerPort: 1883,
			ClientID:   "hyper2000-monitor",
			Topics:     []string{"hyper2000/+/status"},
			QOS:        1,
		},
		Monitor: MonitorConfig{
			Threshold:     1 * time.Hour,
			CheckInterval: 1 * time.Minute,
		},
		Device: DeviceConfig{
			MAC: "AA:BB:CC:DD:EE:FF",
		},
		OpenWRT: OpenWRTConfig{
			Host:          "192.168.1.1",
			WifiInterface: "phy0-ap0",
			SSHKeyPath:    "/run/secrets/openwrt_key",
			SSHUser:       "root",
			SSHPort:       22,
		},
		Backoff: BackoffConfig{
			Initial:    time.Second,
			Multiplier: 2,
			Max:        5 * time.Minute,
			Jitter:     true,
		},
		Logging: LoggingConfig{Level: "info"},
	}

	data, err := yaml.Marshal(example)
	if err != nil {
		return fmt.Errorf("marshal example config: %w", err)
	}

	if err := os.WriteFile(path, data, fs.FileMode(0o644)); err != nil {
		return fmt.Errorf("write example config: %w", err)
	}
	return nil
}
