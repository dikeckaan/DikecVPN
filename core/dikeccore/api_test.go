package dikeccore

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kaandikec/dikecvpn/core/protocol"
)

type stubAdapter struct{}

func (stubAdapter) Name() string                                 { return "stub" }
func (stubAdapter) Start(context.Context, protocol.Config) error { return nil }
func (stubAdapter) Stop() error                                  { return nil }
func (stubAdapter) Stats() protocol.Stats {
	return protocol.Stats{RxBytes: 111, TxBytes: 222, LastHandshakeUnixMs: 333}
}
func (stubAdapter) Health() error { return nil }

func init() {
	protocol.Register("stub", func() protocol.Adapter { return stubAdapter{} })
}

func stubConfigJSON() string {
	return `{"kind":"stub","mtu":1420,"config":{"anything":true}}`
}

func TestStartStopLifecycle(t *testing.T) {
	t.Cleanup(func() { Stop() })

	if err := Start(stubConfigJSON(), 7); err != nil {
		t.Fatalf("Start hata verdi: %v", err)
	}
	if err := Stop(); err != nil {
		t.Fatalf("Stop hata verdi: %v", err)
	}
	// Stop idempotent olmalı — kabuk aynı çağrıyı iki kez yapabilir.
	if err := Stop(); err != nil {
		t.Fatalf("ikinci Stop hata verdi: %v", err)
	}
}

func TestStartRejectsMalformedJSON(t *testing.T) {
	err := Start(`{bozuk`, 7)
	if err == nil {
		t.Fatal("bozuk JSON kabul edildi")
	}
	if !strings.Contains(err.Error(), "JSON") {
		t.Fatalf("hata mesajı JSON'dan bahsetmiyor: %v", err)
	}
}

func TestStartRejectsUnknownKind(t *testing.T) {
	if err := Start(`{"kind":"yok","config":{}}`, 7); err == nil {
		t.Fatal("bilinmeyen protokol kabul edildi")
	}
}

func TestStatsJSONShape(t *testing.T) {
	t.Cleanup(func() { Stop() })
	if err := Start(stubConfigJSON(), 7); err != nil {
		t.Fatalf("Start hata verdi: %v", err)
	}

	var got struct {
		State               string `json:"state"`
		RxBytes             int64  `json:"rx_bytes"`
		TxBytes             int64  `json:"tx_bytes"`
		LastHandshakeUnixMs int64  `json:"last_handshake_unix_ms"`
		Restarts            int64  `json:"restarts"`
	}
	if err := json.Unmarshal([]byte(StatsJSON()), &got); err != nil {
		t.Fatalf("StatsJSON geçerli JSON değil: %v", err)
	}

	if got.State != "running" {
		t.Fatalf("state = %q, beklenen %q", got.State, "running")
	}
	if got.RxBytes != 111 || got.TxBytes != 222 {
		t.Fatalf("sayaçlar = (%d, %d), beklenen (111, 222)", got.RxBytes, got.TxBytes)
	}
	if got.LastHandshakeUnixMs != 333 {
		t.Fatalf("LastHandshakeUnixMs = %d, beklenen 333", got.LastHandshakeUnixMs)
	}
}

func TestStatsJSONWhenStoppedIsValid(t *testing.T) {
	Stop()
	var got map[string]any
	if err := json.Unmarshal([]byte(StatsJSON()), &got); err != nil {
		t.Fatalf("durmuşken StatsJSON geçerli JSON değil: %v", err)
	}
	if got["state"] != "stopped" {
		t.Fatalf("state = %v, beklenen \"stopped\"", got["state"])
	}
}

func TestSetMemoryProbeIsUsed(t *testing.T) {
	called := false
	SetMemoryProbe(probeFunc(func() int64 {
		called = true
		return 40 << 20
	}))
	t.Cleanup(func() { SetMemoryProbe(nil); Stop() })

	if err := Start(stubConfigJSON(), 7); err != nil {
		t.Fatalf("Start hata verdi: %v", err)
	}
	// Watchdog'u doğrudan tetikle — zamanlayıcıyı beklemeye gerek yok.
	tickWatchdogForTest()

	if !called {
		t.Fatal("enjekte edilen bellek probe'u kullanılmadı")
	}
}

// probeFunc, MemoryProbe arayüzünü bir fonksiyondan üretir.
type probeFunc func() int64

func (f probeFunc) AvailableBytes() int64 { return f() }

func TestLogSnapshotIsEmptyWhenStopped(t *testing.T) {
	Stop()
	if got := LogSnapshot(); got != "" {
		t.Fatalf("durmuşken LogSnapshot() = %q, boş string bekleniyordu", got)
	}
}

func TestSetScreenStateDoesNotPanicWhenStopped(t *testing.T) {
	Stop()
	SetScreenState(false)
	SetScreenState(true)
}
