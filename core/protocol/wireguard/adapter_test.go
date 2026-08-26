package wireguard

import (
	"context"
	"errors"
	"testing"

	"github.com/kaandikec/dikecvpn/core/protocol"
)

func TestAdapterName(t *testing.T) {
	if got := New().Name(); got != "wireguard" {
		t.Fatalf("Name() = %q, beklenen %q", got, "wireguard")
	}
}

func TestAdapterIsRegistered(t *testing.T) {
	a, err := protocol.New("wireguard")
	if err != nil {
		t.Fatalf("protocol.New(\"wireguard\") hata verdi: %v", err)
	}
	if a.Name() != "wireguard" {
		t.Fatalf("Name() = %q, beklenen %q", a.Name(), "wireguard")
	}
}

func TestStopOnStoppedAdapterIsNoOp(t *testing.T) {
	a := New()
	if err := a.Stop(); err != nil {
		t.Fatalf("durmuş adaptörde Stop() hata verdi: %v", err)
	}
	if err := a.Stop(); err != nil {
		t.Fatalf("ikinci Stop() hata verdi: %v", err)
	}
}

func TestStartRejectsInvalidConfigBeforeTouchingTUN(t *testing.T) {
	a := New()
	tunCalled := false
	a.SetTUNFactory(func(fd, mtu int) (tunDevice, error) {
		tunCalled = true
		return nil, errors.New("çağrılmamalıydı")
	})

	err := a.Start(context.Background(), protocol.Config{
		Kind: "wireguard",
		Raw:  []byte(`{"private_key":"","peers":[]}`),
		MTU:  1420,
	})
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("err = %v, beklenen ErrInvalidConfig", err)
	}
	if tunCalled {
		t.Fatal("geçersiz config'de TUN oluşturulmamalıydı")
	}
}

func TestStatsOnStoppedAdapterIsZero(t *testing.T) {
	if got := New().Stats(); got != (protocol.Stats{}) {
		t.Fatalf("Stats() = %+v, beklenen sıfır", got)
	}
}

func TestHealthOnStoppedAdapterReturnsError(t *testing.T) {
	if err := New().Health(); err == nil {
		t.Fatal("durmuş adaptörde Health() nil döndü, hata bekleniyordu")
	}
}

func TestParseIpcStatsExtractsCounters(t *testing.T) {
	ipc := "private_key=aa\n" +
		"listen_port=51820\n" +
		"public_key=bb\n" +
		"endpoint=203.0.113.5:51820\n" +
		"last_handshake_time_sec=1700000000\n" +
		"last_handshake_time_nsec=500000000\n" +
		"tx_bytes=1234\n" +
		"rx_bytes=5678\n" +
		"errno=0\n"

	got := parseIpcStats(ipc)

	if got.TxBytes != 1234 {
		t.Fatalf("TxBytes = %d, beklenen 1234", got.TxBytes)
	}
	if got.RxBytes != 5678 {
		t.Fatalf("RxBytes = %d, beklenen 5678", got.RxBytes)
	}
	if want := int64(1700000000)*1000 + 500; got.LastHandshakeUnixMs != want {
		t.Fatalf("LastHandshakeUnixMs = %d, beklenen %d", got.LastHandshakeUnixMs, want)
	}
}

func TestParseIpcStatsSumsMultiplePeers(t *testing.T) {
	ipc := "public_key=aa\ntx_bytes=100\nrx_bytes=200\n" +
		"public_key=bb\ntx_bytes=50\nrx_bytes=25\n"

	got := parseIpcStats(ipc)

	if got.TxBytes != 150 {
		t.Fatalf("TxBytes = %d, beklenen 150", got.TxBytes)
	}
	if got.RxBytes != 225 {
		t.Fatalf("RxBytes = %d, beklenen 225", got.RxBytes)
	}
}

func TestParseIpcStatsHandlesNoHandshake(t *testing.T) {
	got := parseIpcStats("public_key=aa\nlast_handshake_time_sec=0\nlast_handshake_time_nsec=0\n")
	if got.LastHandshakeUnixMs != 0 {
		t.Fatalf("LastHandshakeUnixMs = %d, el sıkışma yokken 0 bekleniyordu",
			got.LastHandshakeUnixMs)
	}
}
