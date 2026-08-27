package tunnel

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kaandikec/dikecvpn/core/protocol"
)

type fakeAdapter struct {
	mu         sync.Mutex
	startCalls int
	stopCalls  int
	lastCfg    protocol.Config
	startErr   error
	// onStart, her Start çağrısında (mu tutulmadan) mevcut çağrı sayısıyla
	// çağrılır. Testlerin, doRestart'ın ikinci Start çağrısını istedikleri
	// an serbest bırakana kadar bloklamasını sağlar — zamanlamaya
	// güvenmeden restarting bayrağının true kaldığı pencereyi gözlemlenebilir
	// kılar.
	onStart func(n int)
}

func (f *fakeAdapter) Name() string { return "fake" }

func (f *fakeAdapter) Start(_ context.Context, cfg protocol.Config) error {
	f.mu.Lock()
	f.startCalls++
	n := f.startCalls
	f.lastCfg = cfg
	err := f.startErr
	hook := f.onStart
	f.mu.Unlock()

	if hook != nil {
		hook(n)
	}
	return err
}

func (f *fakeAdapter) Stop() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopCalls++
	return nil
}

func (f *fakeAdapter) Stats() protocol.Stats {
	return protocol.Stats{RxBytes: 10, TxBytes: 20}
}

func (f *fakeAdapter) Health() error { return nil }

func (f *fakeAdapter) counts() (start, stop int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.startCalls, f.stopCalls
}

func (f *fakeAdapter) cfg() protocol.Config {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastCfg
}

func (f *fakeAdapter) setOnStart(hook func(n int)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onStart = hook
}

// newTestSupervisor, her çağrıda aynı fake adaptörü döndüren bir supervisor kurar.
func newTestSupervisor() (*Supervisor, *fakeAdapter, *ConnLimiter) {
	fa := &fakeAdapter{}
	l := NewConnLimiter(4, 90*time.Second)
	s := NewSupervisor(l)
	s.SetAdapterFactory(func(kind string) (protocol.Adapter, error) {
		return fa, nil
	})
	return s, fa, l
}

func waitForRestarts(t *testing.T, s *Supervisor, want int64) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if s.Restarts() == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("Restarts() = %d, beklenen %d (zaman aşımı)", s.Restarts(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestStartInvokesAdapter(t *testing.T) {
	s, fa, _ := newTestSupervisor()

	cfg := protocol.Config{Kind: "fake", TunFD: 42, MTU: 1420}
	if err := s.Start(context.Background(), cfg); err != nil {
		t.Fatalf("Start hata verdi: %v", err)
	}

	start, _ := fa.counts()
	if start != 1 {
		t.Fatalf("adapter.Start %d kez çağrıldı, beklenen 1", start)
	}
}

func TestStartTwiceIsRejected(t *testing.T) {
	s, _, _ := newTestSupervisor()
	cfg := protocol.Config{Kind: "fake", TunFD: 42}

	if err := s.Start(context.Background(), cfg); err != nil {
		t.Fatalf("1. Start hata verdi: %v", err)
	}
	if err := s.Start(context.Background(), cfg); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("2. Start err = %v, beklenen ErrAlreadyRunning", err)
	}
}

func TestOnRestartRebuildsAdapterPreservingTunFD(t *testing.T) {
	s, fa, _ := newTestSupervisor()
	cfg := protocol.Config{Kind: "fake", TunFD: 42, MTU: 1420}
	if err := s.Start(context.Background(), cfg); err != nil {
		t.Fatalf("Start hata verdi: %v", err)
	}

	s.OnRestart()
	waitForRestarts(t, s, 1)

	start, stop := fa.counts()
	if start != 2 {
		t.Fatalf("adapter.Start %d kez çağrıldı, beklenen 2", start)
	}
	if stop != 1 {
		t.Fatalf("adapter.Stop %d kez çağrıldı, beklenen 1", stop)
	}
	if got := fa.cfg().TunFD; got != 42 {
		t.Fatalf("yeniden başlatmada TunFD = %d, korunması bekleniyordu (42)", got)
	}
}

// Watchdog art arda tetiklerse tek bir yeniden doğuş olmalı.
//
// Zamanlamaya güvenmemek için: fake adaptörün yeniden doğuşa ait ikinci
// Start çağrısını (n==2) elle serbest bırakılana kadar bloklarız. Bu süre
// boyunca restarting bayrağı kesinlikle true kalır, dolayısıyla 10 eşzamanlı
// OnRestart() çağrısının dokuzunun CompareAndSwap'i — zamanlama ne olursa
// olsun — başarısız olmak zorundadır.
func TestConcurrentOnRestartCollapsesToOne(t *testing.T) {
	s, fa, _ := newTestSupervisor()
	s.Start(context.Background(), protocol.Config{Kind: "fake", TunFD: 42})

	entered := make(chan struct{})
	release := make(chan struct{})
	fa.setOnStart(func(n int) {
		if n == 2 {
			close(entered)
			<-release
		}
	})

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.OnRestart() }()
	}
	// Tüm tetikleyiciler CompareAndSwap denemesini bitirene kadar bekle.
	// doRestart bu sırada ikinci Start çağrısında bloklu olduğundan
	// restarting hâlâ true'dur; hiçbiri yeni bir yeniden doğuş başlatamaz.
	wg.Wait()

	// Yeniden doğuşun gerçekten ikinci Start'a ulaştığını doğrula, sonra
	// serbest bırak.
	<-entered
	close(release)

	waitForRestarts(t, s, 1)

	if got := s.Restarts(); got != 1 {
		t.Fatalf("Restarts() = %d, beklenen 1", got)
	}
	if start, _ := fa.counts(); start != 2 {
		t.Fatalf("adapter.Start %d kez çağrıldı, beklenen 2", start)
	}
}

func TestOnRestartOnStoppedSupervisorDoesNothing(t *testing.T) {
	s, fa, _ := newTestSupervisor()

	s.OnRestart()
	time.Sleep(50 * time.Millisecond)

	if got := s.Restarts(); got != 0 {
		t.Fatalf("Restarts() = %d, durmuş supervisor'da 0 bekleniyordu", got)
	}
	if start, _ := fa.counts(); start != 0 {
		t.Fatalf("adapter.Start %d kez çağrıldı, beklenen 0", start)
	}
}

func TestOnPauseAcceptBlocksNewConnections(t *testing.T) {
	s, _, l := newTestSupervisor()

	s.OnPauseAccept()
	if _, err := l.Acquire(func() {}); !errors.Is(err, ErrAcceptPaused) {
		t.Fatalf("err = %v, beklenen ErrAcceptPaused", err)
	}

	s.OnRecovered()
	if _, err := l.Acquire(func() {}); err != nil {
		t.Fatalf("OnRecovered sonrası Acquire hata verdi: %v", err)
	}
}

func TestOnReclaimReapsIdleConnections(t *testing.T) {
	s, _, l := newTestSupervisor()

	now := time.Unix(1000, 0)
	l.SetClock(func() time.Time { return now })

	var closed atomic.Int64
	l.Acquire(func() { closed.Add(1) })
	now = now.Add(5 * time.Minute)

	s.OnReclaim()

	if got := closed.Load(); got != 1 {
		t.Fatalf("%d bağlantı kapatıldı, beklenen 1", got)
	}
}

// TestStopWaitsForInFlightRestart, madde A'nın regresyon testidir: bir
// doRestart, eski adaptörü zaten temizleyip (s.adapter == nil) yeni adaptörün
// a.Start çağrısında bloklanmışken Stop() çağrılırsa, Stop() bu çağrı
// TunFD'ye dokunmayı bitirene kadar dönmemelidir. Eski kodda Stop(), adapter
// nil olduğu için hemen "nil" döner — bu test o davranışa karşı kırmızı
// başlar.
func TestStopWaitsForInFlightRestart(t *testing.T) {
	s, fa, _ := newTestSupervisor()
	if err := s.Start(context.Background(), protocol.Config{Kind: "fake", TunFD: 42}); err != nil {
		t.Fatalf("Start hata verdi: %v", err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	fa.setOnStart(func(n int) {
		if n == 2 {
			close(entered)
			<-release
		}
	})

	s.OnRestart()
	<-entered // doRestart artık a.Start içinde bloklu; s.adapter zaten nil.

	stopReturned := make(chan struct{})
	go func() {
		s.Stop()
		close(stopReturned)
	}()

	select {
	case <-stopReturned:
		t.Fatal("Stop() döndü ama yeniden doğuş hâlâ TunFD'ye dokunuyordu (a.Start bloklu)")
	case <-time.After(50 * time.Millisecond):
		// Beklenen: Stop() hâlâ bekliyor.
	}

	close(release) // doRestart'ın bloklu a.Start çağrısını tamamlamasına izin ver.

	select {
	case <-stopReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop() zaman aşımına uğradı — yeniden doğuş asla bitmedi mi?")
	}

	if s.Running() {
		t.Fatal("Stop() sonrası tünel hâlâ çalışıyor görünüyor")
	}
	if s.Adapter() != nil {
		t.Fatal("Stop() sonrası arka planda canlı bir adaptör kaldı")
	}
}

// TestStopWinsOverSlowStart, madde B'nin regresyon testidir: Start() kilit
// dışında (a.Start içinde) bloklanmışken Stop() çağrılırsa, Stop() kazanmalı
// — Start ErrStartCancelled ile dönmeli ve kendi kaldırdığı adaptörü
// yayınlamadan durdurmalıdır. Eski kodda Start, kilidi bıraktıktan sonra
// hiçbir kuşak kontrolü yapmadan adapter/running'i koşulsuz yayınlar.
func TestStopWinsOverSlowStart(t *testing.T) {
	s, fa, _ := newTestSupervisor()

	entered := make(chan struct{})
	release := make(chan struct{})
	fa.setOnStart(func(n int) {
		if n == 1 {
			close(entered)
			<-release
		}
	})

	startErrCh := make(chan error, 1)
	go func() {
		startErrCh <- s.Start(context.Background(), protocol.Config{Kind: "fake", TunFD: 7})
	}()

	<-entered // Start şu an a.Start içinde bloklu; henüz yayınlanmadı.

	if err := s.Stop(); err != nil {
		t.Fatalf("Stop hata verdi: %v", err)
	}

	close(release) // Start'ın bloklu a.Start çağrısını serbest bırak.

	select {
	case err := <-startErrCh:
		if !errors.Is(err, ErrStartCancelled) {
			t.Fatalf("Start err = %v, beklenen ErrStartCancelled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Start() zaman aşımına uğradı")
	}

	if s.Running() {
		t.Fatal("Stop() sonrası tünel hâlâ çalışıyor görünüyor")
	}
	if s.Adapter() != nil {
		t.Fatal("iptal edilen Start sonrası arka planda canlı bir adaptör kaldı")
	}
	if _, stop := fa.counts(); stop != 1 {
		t.Fatalf("iptal edilen Start'ın adaptörü durdurulmadı (Stop çağrı sayısı=%d)", stop)
	}
}

// TestDoRestartResumesAcceptOnFailure, madde D1'in regresyon testidir:
// doRestart'ın başarısız Start yolu, ResumeAccept'i atlamamalıdır — aksi
// hâlde OnPauseAccept ile duraklatılan limiter sonsuza dek duraklamış kalır.
func TestDoRestartResumesAcceptOnFailure(t *testing.T) {
	s, fa, l := newTestSupervisor()
	if err := s.Start(context.Background(), protocol.Config{Kind: "fake", TunFD: 42}); err != nil {
		t.Fatalf("Start hata verdi: %v", err)
	}

	// Watchdog'un LevelRestart'a doğrudan atlarken yaptığı gibi: önce kabul
	// duraklatılır, sonra yeniden doğuş tetiklenir.
	s.OnPauseAccept()
	if _, err := l.Acquire(func() {}); !errors.Is(err, ErrAcceptPaused) {
		t.Fatalf("err = %v, beklenen ErrAcceptPaused", err)
	}

	fa.mu.Lock()
	fa.startErr = errors.New("yeniden doğuşta kasıtlı hata")
	fa.mu.Unlock()

	s.OnRestart()

	// doRestart'ın bitmesini bekle: running false olur (başarısız kalıcı
	// yeniden doğuş).
	deadline := time.Now().Add(3 * time.Second)
	for s.Running() {
		if time.Now().After(deadline) {
			t.Fatal("doRestart zaman aşımına uğradı")
		}
		time.Sleep(5 * time.Millisecond)
	}

	if _, err := l.Acquire(func() {}); err != nil {
		t.Fatalf("başarısız yeniden doğuş sonrası Acquire hâlâ duraklatılmış: %v", err)
	}
}

func TestStopPreventsFurtherRestarts(t *testing.T) {
	s, fa, _ := newTestSupervisor()
	s.Start(context.Background(), protocol.Config{Kind: "fake", TunFD: 42})

	if err := s.Stop(); err != nil {
		t.Fatalf("Stop hata verdi: %v", err)
	}

	s.OnRestart()
	time.Sleep(50 * time.Millisecond)

	if got := s.Restarts(); got != 0 {
		t.Fatalf("Restarts() = %d, Stop sonrası 0 bekleniyordu", got)
	}
	if _, stop := fa.counts(); stop != 1 {
		t.Fatalf("adapter.Stop %d kez çağrıldı, beklenen 1", stop)
	}
}
