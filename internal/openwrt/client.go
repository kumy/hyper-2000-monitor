package openwrt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/kumy/zendure-monitor/internal/config"
)

// Client abstracts interactions with an OpenWrt router.
type Client struct {
	cfg    config.OpenWRTConfig
	runner commandRunner
}

type commandRunner interface {
	Run(ctx context.Context, args []string) ([]byte, error)
}

// NewClient creates a new OpenWrt client.
func NewClient(cfg config.OpenWRTConfig) (*Client, error) {
	var runner commandRunner
	if strings.TrimSpace(cfg.SSHKeyPath) != "" {
		r, err := newSSHRunner(cfg)
		if err != nil {
			return nil, err
		}
		runner = r
	} else {
		runner = &localRunner{}
	}
	return &Client{cfg: cfg, runner: runner}, nil
}

// AssociatedClients returns the list of connected MAC addresses.
func (c *Client) AssociatedClients(ctx context.Context) ([]string, error) {
	payload := fmt.Sprintf("{\"device\":\"%s\"}", c.cfg.WifiInterface)
	out, err := c.runner.Run(ctx, []string{"ubus", "call", "iwinfo", "assoclist", payload})
	if err != nil {
		return nil, fmt.Errorf("query assoclist: %w", err)
	}
	var resp assocListResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, fmt.Errorf("parse assoclist response: %w", err)
	}
	result := make([]string, 0, len(resp.Results))
	for _, entry := range resp.Results {
		result = append(result, strings.ToLower(entry.MAC))
	}
	return result, nil
}

// DisconnectClient removes the provided MAC address from the AP.
func (c *Client) DisconnectClient(ctx context.Context, mac string) error {
	mac = strings.ToLower(mac)
	hostapdService := fmt.Sprintf("hostapd.%s", c.cfg.WifiInterface)
	payload := fmt.Sprintf("{\"addr\":\"%s\",\"reason\":1,\"deauth\":true,\"ban_time\":0}", mac)
	if _, err := c.runner.Run(ctx, []string{"ubus", "call", hostapdService, "del_client", payload}); err != nil {
		return fmt.Errorf("disconnect client %s: %w", mac, err)
	}
	return nil
}

type assocListResponse struct {
	Results []struct {
		MAC string `json:"mac"`
	} `json:"results"`
}

type localRunner struct{}

func (r *localRunner) Run(ctx context.Context, args []string) ([]byte, error) {
	if len(args) == 0 {
		return nil, errors.New("missing command")
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("command failed: %w: %s", err, out)
	}
	return out, nil
}

type sshRunner struct {
	cfg    config.OpenWRTConfig
	signer ssh.Signer
	user   string
	port   int
	client *ssh.Client
	mu     sync.Mutex
}

func newSSHRunner(cfg config.OpenWRTConfig) (*sshRunner, error) {
	keyPath := strings.TrimSpace(cfg.SSHKeyPath)
	keyData, err := osReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read ssh key: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(keyData)
	if err != nil {
		return nil, fmt.Errorf("parse ssh key: %w", err)
	}
	   user := cfg.SSHUser
	   if strings.TrimSpace(user) == "" {
		   user = "root"
	   }
	port := cfg.SSHPort
	if port == 0 {
		port = 22
	}
	return &sshRunner{
		cfg:    cfg,
		signer: signer,
		user:   user,
		port:   port,
	}, nil
}

func (r *sshRunner) Run(ctx context.Context, args []string) ([]byte, error) {
	conn, err := r.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	session, err := conn.NewSession()
	if err != nil {
		return nil, fmt.Errorf("create ssh session: %w", err)
	}
	defer session.Close()

	command := buildShellCommand(args)
	var buf bytes.Buffer
	session.Stdout = &buf
	session.Stderr = &buf
	done := make(chan error, 1)

	if err := session.Start(command); err != nil {
		return nil, fmt.Errorf("start remote command: %w", err)
	}

	go func() {
		done <- session.Wait()
	}()

	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGKILL)
		<-done
		return nil, ctx.Err()
	case err := <-done:
		if err != nil {
			return nil, fmt.Errorf("remote command failed: %w: %s", err, buf.String())
		}
		return buf.Bytes(), nil
	}
}

func (r *sshRunner) clientFor(ctx context.Context) (*ssh.Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.client != nil {
		return r.client, nil
	}

	addr := fmt.Sprintf("%s:%d", r.cfg.Host, r.port)
	dialConfig := &ssh.ClientConfig{
		User:            r.user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(r.signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         15 * time.Second,
	}
	client, err := ssh.Dial("tcp", addr, dialConfig)
	if err != nil {
		return nil, fmt.Errorf("dial ssh %s: %w", addr, err)
	}
	r.client = client
	return r.client, nil
}

func buildShellCommand(args []string) string {
	escaped := make([]string, 0, len(args))
	for _, arg := range args {
		escaped = append(escaped, shellEscape(arg))
	}
	return strings.Join(escaped, " ")
}

func shellEscape(s string) string {
	if s == "" {
		return "''"
	}
	if !strings.ContainsAny(s, " \t\n\r\"'\\$`") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// osReadFile is defined for testing overrides.
var osReadFile = func(path string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(path))
}
