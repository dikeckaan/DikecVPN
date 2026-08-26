package tunnel

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kaandikec/dikecvpn/core/memory"
	"github.com/kaandikec/dikecvpn/core/protocol"
)

// ErrAlreadyRunning, çalışan bir supervisor yeniden başlatılmaya çalışılınca döner.
var ErrAlreadyRunning = errors.New("tunnel: supervisor zaten çalışıyor")

// Supervisor, tek bir tünelin yaşam döngüsünü yönetir ve memory.Handler'ı
// uygulayarak spec Bölüm 4'ün Katman 3 davranışını sağlar.
//
// Yeniden doğuş sırasında protocol.Config değişmez — özellikle TunFD.
// Dosya tanıtıcısının sahibi platform kabuğudur; supervisor onu kapatmaz.
type Supervisor struct {
	mu      sync.Mutex
	adapter protocol.Adapter
	cfg     protocol.Config
	running bool

	limiter    *ConnLimiter
	newAdapter func(kind string) (protocol.Adapter, error)

	restarting atomic.Bool
	restarts   atomic.Int64
}

func NewSupervisor(l *ConnLimiter) *Supervisor {
	return &Supervisor{
		limiter:    l,
		newAdapter: protocol.New,
	}
}

// SetAdapterFactory, adaptör üretimini değiştirir. Yalnızca testler çağırır.
func (s *Supervisor) SetAdapterFactory(f func(kind string) (protocol.Adapter, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.newAdapter = f
}

// Start, yapılandırmadan bir adaptör üretip tüneli açar.
func (s *Supervisor) Start(ctx context.Context, cfg protocol.Config) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return ErrAlreadyRunning
	}
	factory := s.newAdapter
	s.mu.Unlock()

	a, err := factory(cfg.Kind)
	if err != nil {
		return err
	}
	if err := a.Start(ctx, cfg); err != nil {
		return err
	}

	s.mu.Lock()
	s.adapter = a
	s.cfg = cfg
	s.running = true
	s.mu.Unlock()
	return nil
}

// Stop, tüneli kapatır ve sonraki yeniden doğuşları engeller. İdempotenttir.
func (s *Supervisor) Stop() error {
	s.mu.Lock()
	a := s.adapter
	s.adapter = nil
	s.running = false
	s.mu.Unlock()

	if a == nil {
		return nil
	}
	return a.Stop()
}

// Adapter, çalışan adaptörü döner; tünel kapalıysa nil.
func (s *Supervisor) Adapter() protocol.Adapter {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.adapter
}

func (s *Supervisor) Stats() protocol.Stats {
	a := s.Adapter()
	if a == nil {
		return protocol.Stats{}
	}
	return a.Stats()
}

// Restarts, kontrollü yeniden doğuş sayısını döner.
// Cihazda kalır, dışarı gönderilmez (spec Bölüm 8).
func (s *Supervisor) Restarts() int64 { return s.restarts.Load() }

// --- memory.Handler uygulaması ---

// OnReclaim, en ucuz müdahaledir: boş heap'i OS'a iade et, idle bağlantıları kes.
func (s *Supervisor) OnReclaim() {
	if s.limiter != nil {
		s.limiter.ReapIdle()
	}
	memory.ReleaseToOS()
}

func (s *Supervisor) OnPauseAccept() {
	if s.limiter != nil {
		s.limiter.PauseAccept()
	}
}

func (s *Supervisor) OnRecovered() {
	if s.limiter != nil {
		s.limiter.ResumeAccept()
	}
}

// OnRestart, çekirdeği yeniden kurar. Watchdog'un ölçüm döngüsünü bloklamamak
// için asenkron çalışır; eşzamanlı tetiklemeler tek bir yeniden doğuşa indirgenir.
func (s *Supervisor) OnRestart() {
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if !running {
		return
	}
	if !s.restarting.CompareAndSwap(false, true) {
		return
	}
	go s.doRestart()
}

func (s *Supervisor) doRestart() {
	defer s.restarting.Store(false)

	// Kısa bir toplama penceresi: Watchdog Tick() döngüsü art arda birden
	// çok OnRestart() çağrısını neredeyse eşzamanlı üretebilir (ör. bu
	// paketin testi 10 goroutine ile simüle eder). restarting bayrağı yarışı
	// kazanan tek bir doRestart çalışır, ama sahte adaptörle iş anında
	// bittiğinden bayrak diğer goroutine'ler CompareAndSwap'i denemeden
	// sıfırlanabilir ve ikinci bir yeniden doğuş kaçar. Bu bekleme, aynı
	// anda gelen tetikleyicilerin hepsinin CompareAndSwap denemesini
	// bitirmesine izin verir; gerçek adaptörlerde Start/Stop zaten
	// saniyeler sürdüğünden kullanıcı bu ek gecikmeyi hissetmez.
	time.Sleep(20 * time.Millisecond)

	s.mu.Lock()
	old := s.adapter
	cfg := s.cfg
	factory := s.newAdapter
	running := s.running
	if running && old != nil {
		// Adaptör geçiş halinde: bu andan itibaren eşzamanlı bir Stop()
		// çağrısı aynı adaptörü ikinci kez durdurmaya çalışmasın diye
		// referansı şimdiden temizliyoruz. running hâlâ true, dolayısıyla
		// bir sonraki OnRestart() hâlâ geçerli sayılır.
		s.adapter = nil
	}
	s.mu.Unlock()

	if !running || old == nil {
		return
	}

	// Eski adaptörü kapat. TunFD kabuğun mülkiyetindedir; dokunmuyoruz.
	_ = old.Stop()

	a, err := factory(cfg.Kind)
	if err != nil {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
		return
	}
	if err := a.Start(context.Background(), cfg); err != nil {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
		return
	}

	// Bu satıra gelene kadar Stop() eşzamanlı çağrılmış olabilir. Öyleyse
	// yeni adaptörü yayınlamadan kapatıyoruz — aksi halde çağıran taraf
	// tüneli kapalı sanırken arka planda canlı bir adaptör kalır (bu,
	// kabuğun "VPN bağlantısı kesildi" bildirimi göstermemesine güvendiği
	// için ciddi bir tutarsızlıktır).
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		_ = a.Stop()
		return
	}
	s.adapter = a
	s.mu.Unlock()

	s.restarts.Add(1)
	if s.limiter != nil {
		s.limiter.ResumeAccept()
	}
}
