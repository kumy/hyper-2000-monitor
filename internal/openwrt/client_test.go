package openwrt

import (
	"context"
	"errors"
	"testing"

	"github.com/kumy/zendure-monitor/internal/config"
)

type fakeRunner struct {
	inputs [][]string
	output []byte
	err    error
}

func (f *fakeRunner) Run(_ context.Context, args []string) ([]byte, error) {
	f.inputs = append(f.inputs, append([]string{}, args...))
	if f.err != nil {
		return nil, f.err
	}
	return f.output, nil
}

func TestAssociatedClientsParsesOutput(t *testing.T) {
	runner := &fakeRunner{output: []byte(`{"results":[{"mac":"AA:BB"},{"mac":"cc:dd"}]}`)}
	cfg := config.OpenWRTConfig{WifiInterface: "phy0-ap0"}
	client := &Client{cfg: cfg, runner: runner}

	macs, err := client.AssociatedClients(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(macs) != 2 {
		t.Fatalf("expected 2 macs, got %d", len(macs))
	}
	if macs[0] != "aa:bb" || macs[1] != "cc:dd" {
		t.Fatalf("macs not normalised: %v", macs)
	}

	expectedArgs := []string{"ubus", "call", "iwinfo", "assoclist", "{\"device\":\"phy0-ap0\"}"}
	if len(runner.inputs) != 1 {
		t.Fatalf("expected 1 call, got %d", len(runner.inputs))
	}
	got := runner.inputs[0]
	if len(got) != len(expectedArgs) {
		t.Fatalf("unexpected argument length. want %d got %d", len(expectedArgs), len(got))
	}
	for i := range expectedArgs {
		if got[i] != expectedArgs[i] {
			t.Fatalf("arg %d mismatch: want %s got %s", i, expectedArgs[i], got[i])
		}
	}
}

func TestAssociatedClientsPropagatesErrors(t *testing.T) {
	runner := &fakeRunner{err: errors.New("boom")}
	client := &Client{cfg: config.OpenWRTConfig{WifiInterface: "wlan0"}, runner: runner}
	if _, err := client.AssociatedClients(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}

func TestDisconnectClientInvokesHostapd(t *testing.T) {
	runner := &fakeRunner{}
	client := &Client{cfg: config.OpenWRTConfig{WifiInterface: "phy0-ap0"}, runner: runner}

	if err := client.DisconnectClient(context.Background(), "AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := []string{"ubus", "call", "hostapd.phy0-ap0", "del_client", "{\"addr\":\"aa:bb:cc:dd:ee:ff\",\"reason\":1,\"deauth\":true,\"ban_time\":0}"}
	if len(runner.inputs) != 1 {
		t.Fatalf("expected 1 call, got %d", len(runner.inputs))
	}
	got := runner.inputs[0]
	if len(got) != len(expected) {
		t.Fatalf("unexpected args length: want %d got %d", len(expected), len(got))
	}
	for i := range expected {
		if got[i] != expected[i] {
			t.Fatalf("arg %d mismatch: want %s got %s", i, expected[i], got[i])
		}
	}
}

func TestShellEscape(t *testing.T) {
	cases := map[string]string{
		"simple":     "simple",
		"with space": "'with space'",
		"mix'quote":  "'mix'\\''quote'",
		"":           "''",
	}

	for input, expected := range cases {
		got := shellEscape(input)
		if got != expected {
			t.Errorf("shellEscape(%q) = %q want %q", input, got, expected)
		}
	}
}
