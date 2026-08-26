package dikeccore

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/kaandikec/dikecvpn/core/protocol"
)

// slowAdapter, Start çağrısını release kapanana kadar bloklar. Bu, testin
// Start() hâlâ kilit dışında çalışırken Stop() çağırıp yarışı elle
// tetiklemesini sağlar — sleep'e güvenmeden.
type slowAdapter struct {
	mu      sync.Mutex
	started bool
	stopped bool
	entered chan struct{}
	release chan struct{}
}

func (a *slowAdapter) Name() string { return "slow-race" }

func (a *slowAdapter) Start(context.Context, protocol.Config) error {
	close(a.entered)
	<-a.release
	a.mu.Lock()
	a.started = true
	a.mu.Unlock()
	return nil
}

func (a *slowAdapter) Stop() error {
	a.mu.Lock()
	a.stopped = true
	a.mu.Unlock()
	return nil
}

func (a *slowAdapter) Stats() protocol.Stats { return protocol.Stats{} }
func (a *slowAdapter) Health() error         { return nil }

func (a *slowAdapter) wasStopped() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stopped
}

// slowAdapterCh, factory'nin ürettiği örneği doğrudan teste iletir. Paylaşılan
// bir değişkeni yoklamak yerine (bu, -count>1 altında bir önceki
// yinelemeden kalan, kanalları zaten kapatılmış bir örneğin yanlışlıkla
// yakalanmasına — ve "close of closed channel" panic'ine — yol açabiliyordu),
// her Start() çağrısı kendi örneğini kanaldan tam olarak bir kez alır.
var slowAdapterCh = make(chan *slowAdapter, 1)

func init() {
	protocol.Register("slow-race", func() protocol.Adapter {
		a := &slowAdapter{entered: make(chan struct{}), release: make(chan struct{})}
		slowAdapterCh <- a
		return a
	})
}

// TestStartStopRaceLeavesNoOrphanedTunnel, sıradan bir "bağlan, hemen
// bağlantıyı kes" kullanıcı etkileşimini simüle eder: Start() henüz
// s.Start(ctx, cfg) içinde bloklu iken Stop() çağrılır. Kuşak sayacı
// olmadan bu, sup/watchdog'un Stop() tarafından temizlenmesine rağmen
// Start()'ın gerçek bir tüneli ayağa kaldırıp yayınlamasına, ardından nil
// bir watchdog üzerinde Tick() çağrılarak sürecin çökmesine yol açar.
func TestStartStopRaceLeavesNoOrphanedTunnel(t *testing.T) {
	t.Cleanup(func() { Stop() })

	startErrCh := make(chan error, 1)
	go func() {
		startErrCh <- Start(`{"kind":"slow-race","mtu":1420,"config":{}}`, 7)
	}()

	// factory tam olarak bu çağrı için kendi örneğini kanala gönderir;
	// yoklama yok, yarış yok.
	var a *slowAdapter
	select {
	case a = <-slowAdapterCh:
	case <-time.After(3 * time.Second):
		t.Fatal("slowAdapter oluşturulmadı (zaman aşımı)")
	}

	select {
	case <-a.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("slowAdapter.Start'a girilmedi (zaman aşımı)")
	}

	// Start hâlâ a.Start() içinde bloklu iken Stop() çağır — asıl yarış
	// penceresi budur.
	if err := Stop(); err != nil {
		t.Fatalf("Stop hata verdi: %v", err)
	}

	// Start'ın devam etmesine izin ver.
	close(a.release)

	<-startErrCh

	var got struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal([]byte(StatsJSON()), &got); err != nil {
		t.Fatalf("StatsJSON geçerli JSON değil: %v", err)
	}
	if got.State == "running" {
		t.Fatalf("state = %q, Start/Stop yarışından sonra tünel hâlâ \"running\" görünüyor", got.State)
	}

	deadline := time.Now().Add(3 * time.Second)
	for !a.wasStopped() {
		if time.Now().After(deadline) {
			t.Fatal("adaptör hiç Stop() almadı — tünel arka planda sızmış olabilir")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
