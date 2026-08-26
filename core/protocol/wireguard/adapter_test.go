package wireguard

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"golang.zx2c4.com/wireguard/tun"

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

// fakeTUN, gerçek bir wireguard-go device.Device'ı canlı tutmaya yetecek
// asgari bir tun.Device sahtesidir. Read(), Close() çağrılana kadar bloklanır;
// böylece device.Close() çağrıldığında RoutineReadFromTUN temiz çıkar ve
// device.Close() sonsuza dek beklemez.
type fakeTUN struct {
	closeOnce sync.Once
	closeCh   chan struct{}
	eventsCh  chan tun.Event
	closed    atomic.Bool
}

func newFakeTUN() *fakeTUN {
	return &fakeTUN{
		closeCh:  make(chan struct{}),
		eventsCh: make(chan tun.Event),
	}
}

func (f *fakeTUN) File() *os.File { return nil }

func (f *fakeTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	<-f.closeCh
	return 0, io.EOF
}

func (f *fakeTUN) Write(bufs [][]byte, offset int) (int, error) { return len(bufs), nil }
func (f *fakeTUN) MTU() (int, error)                            { return 1420, nil }
func (f *fakeTUN) Name() (string, error)                        { return "faketun0", nil }
func (f *fakeTUN) Events() <-chan tun.Event                     { return f.eventsCh }
func (f *fakeTUN) BatchSize() int                               { return 1 }

func (f *fakeTUN) Close() error {
	f.closed.Store(true)
	f.closeOnce.Do(func() {
		close(f.closeCh)
		close(f.eventsCh)
	})
	return nil
}

// randKeyB64, decodeKey'in uzunluk denetimini geçen rastgele bir base64
// anahtar üretir. Eğrisel geçerlilik gerekmez — Parse yalnızca uzunluğa bakar.
func randKeyB64(t *testing.T) string {
	t.Helper()
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("rastgele anahtar üretilemedi: %v", err)
	}
	return base64.StdEncoding.EncodeToString(b[:])
}

// mustValidRaw, Parse'ı geçecek asgari geçerli bir yapılandırma üretir.
func mustValidRaw(t *testing.T) []byte {
	t.Helper()
	raw, err := json.Marshal(Config{
		PrivateKey: randKeyB64(t),
		Addresses:  []string{"10.9.0.2/32"},
		MTU:        1420,
		Peers: []Peer{{
			PublicKey:  randKeyB64(t),
			Endpoint:   "127.0.0.1:59999",
			AllowedIPs: []string{"10.9.0.0/24"},
		}},
	})
	if err != nil {
		t.Fatalf("config marshal edilemedi: %v", err)
	}
	return raw
}

// TestStopDuringStartWinsAndPublishesNothing, Kritik bulgu 2'yi kanıtlar:
// Start hâlâ yavaş kısmındayken (TUN kurulumu) Stop() çağrılırsa, çağıran
// "durduruldu" cevabını alır ve arka planda hiçbir tünel yayınlanmaz.
// Düzeltmeden önceki kodda Stop() burada nil dönüp state=Stopped derdi,
// ama Start daha sonra a.dev'i sessizce yayınlayıp state=Running yapardı —
// çağıran kapalı sanırken tünel açık kalırdı.
func TestStopDuringStartWinsAndPublishesNothing(t *testing.T) {
	a := New()

	entered := make(chan struct{})
	proceed := make(chan struct{})

	a.SetTUNFactory(func(fd, mtu int) (tunDevice, error) {
		close(entered)
		<-proceed
		return newFakeTUN(), nil
	})

	raw := mustValidRaw(t)

	var wg sync.WaitGroup
	var startErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		startErr = a.Start(context.Background(), protocol.Config{
			Kind: "wireguard", Raw: raw, TunFD: -1, MTU: 1420,
		})
	}()

	<-entered // Start'ın TUN fabrikasının içinde olduğundan emin ol
	if err := a.Stop(); err != nil {
		t.Fatalf("Start ortasında Stop() hata verdi: %v", err)
	}
	close(proceed) // Start'ın devam etmesine izin ver
	wg.Wait()

	if !errors.Is(startErr, ErrStartCancelled) {
		t.Fatalf("Start() = %v, beklenen ErrStartCancelled", startErr)
	}
	if got := a.State(); got != protocol.StateStopped {
		t.Fatalf("State() = %v, beklenen StateStopped — yarışan Start arka planda yayınlanmış olabilir", got)
	}
	if got := a.Stats(); got != (protocol.Stats{}) {
		t.Fatalf("Stats() = %+v, beklenen sıfır", got)
	}
}

// TestSupersededStartClosesItsDevice, Önemli bulguyla (Kritik 2 ile aynı kök
// neden) aynı senaryoyu sınar: Stop tarafından geçersiz kılınan bir Start,
// kendi kurduğu cihazı sızdırmamalı — Close() çağrılmalı.
func TestSupersededStartClosesItsDevice(t *testing.T) {
	a := New()

	entered := make(chan struct{})
	proceed := make(chan struct{})
	fakeCh := make(chan *fakeTUN, 1)

	a.SetTUNFactory(func(fd, mtu int) (tunDevice, error) {
		close(entered)
		<-proceed
		f := newFakeTUN()
		fakeCh <- f
		return f, nil
	})

	raw := mustValidRaw(t)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = a.Start(context.Background(), protocol.Config{
			Kind: "wireguard", Raw: raw, TunFD: -1, MTU: 1420,
		})
	}()

	<-entered
	if err := a.Stop(); err != nil {
		t.Fatalf("Start ortasında Stop() hata verdi: %v", err)
	}
	close(proceed)
	wg.Wait()

	f := <-fakeCh
	if !f.closed.Load() {
		t.Fatal("geçersiz kılınmış (superseded) Start'ın kurduğu cihaz kapatılmadı — sızıntı")
	}
}
