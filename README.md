# Hyper2000 Monitor

A Go service that watches a Hyper 2000 battery via MQTT and disconnects it from an OpenWrt access point when the device stops publishing updates for too long.

## Features

- MQTT subscriber with exponential backoff reconnects (Tenacity-inspired).
- Tracks last receive time (message payload optional) for a single device.
- Timeout monitor that verifies association on OpenWrt via `ubus` and disconnects the device if still connected.
- Runs both inside Docker and as a native binary (including OpenWrt via `procd`).
- Configuration via environment variables, config file, and `_FILE` secret indirection (env overrides config).
- Makefile targets for build/test/docker/deployment plus multi-stage Dockerfile, docker-compose, docker-bake.

## Configuration

Configuration is loaded in the following order (later overrides earlier):

1. Config file (YAML). Set `HYPER2000_CONFIG_FILE` or place `config.yaml`/`configs/config.yaml` alongside the binary.
2. Environment variables.
3. `_FILE` suffixed environment variables for secrets.

### Essential Variables

| Variable | Description |
| --- | --- |
| `DEVICE_MAC` | MAC address of the Hyper 2000 device (required). |
| `MQTT_BROKER_HOST` / `MQTT_BROKER_PORT` | MQTT broker location. |
| `MQTT_CLIENT_ID` | Client identifier for the monitor. |
| `MQTT_USERNAME` / `MQTT_PASSWORD` | Broker credentials (or `_FILE` variants). |
| `MQTT_TOPICS` | Comma-separated topics (wildcards supported). |
| `THRESHOLD_SECONDS` | Maximum allowed silence before checking OpenWrt. |
| `CHECK_INTERVAL_SECONDS` | How often to evaluate for silence. |
| `OPENWRT_HOST` / `OPENWRT_PORT` | OpenWrt router location. |
| `OPENWRT_WIFI_IFACE` | Interface name used in `ubus` calls (e.g., `phy0-ap0`). |
| `OPENWRT_SSH_KEY_PATH` | If set, commands are executed over SSH using this key; otherwise they run locally. |
| `OPENWRT_SSH_USER` / `OPENWRT_SSH_PORT` | Override SSH defaults as needed. |
| `LOG_LEVEL` | `debug`, `info`, `warn`, or `error`. |

See `configs/config.example.yaml` for a complete example file.

## Building & Testing

```bash
make test        # Run unit tests
make build       # Compile the binary to ./bin/hyper2000-monitor
make docker-build # Build the container with docker build
make docker-bake # Build via docker buildx bake using docker-bake.hcl
```

## Docker Compose (Development)

A development `docker-compose.yml` is included with an Eclipse Mosquitto broker. Set up secrets before starting:

```bash
mkdir -p secrets
printf 'monitor-password' > secrets/mqtt_password
make docker-compose
```

## Running on OpenWrt

1. Cross-compile the binary for your router architecture (`GOOS=linux GOARCH=<arch> make build`).
2. Copy the binary and configuration to the router.
3. Create a procd init script similar to:
   ```sh
   #!/bin/sh /etc/rc.common
   START=99
   USE_PROCD=1
   start_service() {
       procd_open_instance
       procd_set_param command /usr/bin/hyper2000-monitor
       procd_set_param respawn
       procd_set_param env DEVICE_MAC=AA:BB:CC:DD:EE:FF MQTT_BROKER_HOST=broker
       procd_close_instance
   }
   ```
4. Enable with `/etc/init.d/hyper2000-monitor enable && /etc/init.d/hyper2000-monitor start`.

When running on OpenWrt directly, leave `OPENWRT_SSH_KEY_PATH` unset so commands execute locally.

## Manual OpenWrt Commands

To validate connectivity manually:

```bash
# List clients
ubus call iwinfo assoclist '{"device":"phy0-ap0"}'

# Disconnect a client
ubus call hostapd.phy0-ap0 del_client '{"addr":"AA:BB:CC:DD:EE:FF","reason":1,"deauth":true,"ban_time":0}'
```

With SSH key configured, the application issues the same commands remotely using the key provided.
