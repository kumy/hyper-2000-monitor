package mqtt

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/kumy/zendure-monitor/internal/backoff"
	"github.com/kumy/zendure-monitor/internal/config"
)

// Handler processes incoming MQTT messages.
type Handler func(topic string, payload []byte, received time.Time)

// Client wraps the Paho MQTT client with custom reconnect logic.
type Client struct {
	cfg     config.MQTTConfig
	handler Handler
	logger  *slog.Logger
	backoff backoff.Manager

	client   mqtt.Client
	connLost chan struct{}
	once     sync.Once
}

// New creates a new MQTT client.
func New(cfg config.MQTTConfig, backoffCfg config.BackoffConfig, handler Handler, logger *slog.Logger) (*Client, error) {
	if handler == nil {
		return nil, errors.New("handler must not be nil")
	}
	opts := mqtt.NewClientOptions()
	broker := fmt.Sprintf("tcp://%s:%d", cfg.BrokerHost, cfg.BrokerPort)
	opts.AddBroker(broker)
	opts.SetClientID(cfg.ClientID)
	opts.SetCleanSession(true)
	opts.SetAutoReconnect(false)
	opts.SetConnectRetry(false)
	opts.SetOrderMatters(false)
	opts.SetKeepAlive(60 * time.Second)
	opts.SetPingTimeout(10 * time.Second)

	if cfg.Username != "" {
		opts.SetUsername(cfg.Username)
	}
	if cfg.Password != "" {
		opts.SetPassword(cfg.Password)
	}

	client := &Client{
		cfg:      cfg,
		handler:  handler,
		logger:   logger,
		backoff:  backoff.New(backoffCfg),
		connLost: make(chan struct{}, 1),
	}

	opts.SetDefaultPublishHandler(func(_ mqtt.Client, msg mqtt.Message) {
		client.handler(msg.Topic(), msg.Payload(), time.Now())
	})

	opts.SetConnectionLostHandler(func(_ mqtt.Client, err error) {
		if client.logger != nil {
			client.logger.Warn("mqtt connection lost", slog.Any("error", err))
		}
		select {
		case client.connLost <- struct{}{}:
		default:
		}
	})

	client.client = mqtt.NewClient(opts)
	return client, nil
}

// Run connects to the broker and manages reconnection until the context is cancelled.
func (c *Client) Run(ctx context.Context) error {
	attempt := 0
	for {
		if err := c.connectOnce(ctx); err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			attempt++
			if c.logger != nil {
				c.logger.Warn("mqtt connect failed", slog.Int("attempt", attempt), slog.Any("error", err))
			}
			if waitErr := c.backoff.Wait(ctx, attempt-1); waitErr != nil {
				if errors.Is(waitErr, context.Canceled) {
					return nil
				}
				return waitErr
			}
			continue
		}

		attempt = 0
		select {
		case <-ctx.Done():
			c.client.Disconnect(250)
			return nil
		case <-c.connLost:
			if c.logger != nil {
				c.logger.Warn("mqtt reconnecting")
			}
		}
	}
}

func (c *Client) connectOnce(ctx context.Context) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if c.client == nil {
		return errors.New("mqtt client not initialised")
	}
	token := c.client.Connect()
	if !token.WaitTimeout(30 * time.Second) {
		return errors.New("mqtt connect timeout")
	}
	if err := token.Error(); err != nil {
		return err
	}
	if err := c.subscribeTopics(); err != nil {
		c.client.Disconnect(0)
		return err
	}
	if c.logger != nil {
		c.logger.Info("mqtt connected", slog.String("broker", fmt.Sprintf("%s:%d", c.cfg.BrokerHost, c.cfg.BrokerPort)))
	}
	return nil
}

func (c *Client) subscribeTopics() error {
	if len(c.cfg.Topics) == 0 {
		return errors.New("no topics to subscribe")
	}
	filters := make(map[string]byte, len(c.cfg.Topics))
	for _, t := range c.cfg.Topics {
		filters[t] = byte(c.cfg.QOS)
	}
	token := c.client.SubscribeMultiple(filters, nil)
	if token.Wait() && token.Error() != nil {
		return fmt.Errorf("subscribe: %w", token.Error())
	}
	return nil
}

// Disconnect gracefully disconnects the client. Safe to call multiple times.
func (c *Client) Disconnect() {
	c.once.Do(func() {
		if c.client != nil && c.client.IsConnected() {
			c.client.Disconnect(250)
		}
	})
}
