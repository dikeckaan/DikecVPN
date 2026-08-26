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
}

func (f *fakeAdapter) Name() string { return "fake" }

func (f *fakeAdapter) Start(_ context.Context, cfg protocol.Config) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.startCalls++
	f.lastCfg = cfg
	return f.startErr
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
func TestConcurrentOnRestartCollapsesToOne(t *testing.T) {
	s, fa, _ := newTestSupervisor()
	s.Start(context.Background(), protocol.Config{Kind: "fake", TunFD: 42})

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.OnRestart() }()
	}
	wg.Wait()
	waitForRestarts(t, s, 1)

	// Kısa bir bekleme: ikinci bir yeniden doğuş kaçak olarak başlarsa yakalanır.
	time.Sleep(100 * time.Millisecond)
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
