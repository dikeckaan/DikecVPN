package tunnel

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/kaandikec/dikecvpn/core/memory"
	"github.com/kaandikec/dikecvpn/core/protocol"
)

// ErrAlreadyRunning, çalışan bir supervisor yeniden başlatılmaya çalışılınca döner.
var ErrAlreadyRunning = errors.New("tunnel: supervisor zaten çalışıyor")

// ErrStartCancelled, bir Start çağrısı tamamlanmadan bir Stop() (ya da daha
// yeni bir Start()) araya girdiğinde döner. Çağıran bunu gerçek bir kurulum
// hatasından ayırt edebilir. Aynı desen core/protocol/wireguard/adapter.go
// ve core/dikeccore/api.go'da da kullanılır.
var ErrStartCancelled = errors.New("tunnel: başlatma iptal edildi")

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

	// gen, Start/Stop çiftinin "sahiplik kuşağı"dır. Start, kilit dışında
	// (yavaşça) çalışan a.Start(ctx, cfg) sırasında bir Stop() (ya da daha
	// yeni bir Start()) araya girip gen'i artırırsa, kendi kuşağının artık
	// güncel olmadığını görür ve az önce ayağa kaldırdığı adaptörü
	// yayınlamadan kapatır. core/protocol/wireguard/adapter.go ve
	// core/dikeccore/api.go'daki nesil sayaçlarıyla aynı desendir.
	gen uint64

	restarting atomic.Bool
	restarts   atomic.Int64

	// restartDone, uçuştaki bir doRestart çağrısının bittiğini haber verir.
	// OnRestart, goroutine'i başlatmadan ÖNCE (kilit altında) bu kanalı
	// oluşturur ve doRestart bitişte kapatır. Stop() bunu bekleyerek, bir
	// yeniden doğuş TunFD'ye (a.Start ile) hâlâ dokunabilecekken "durduruldu"
	// diye dönmez — aksi hâlde kabuk tanıtıcıyı kapatırken doRestart onu
	// Dup etmeye çalışabilir (spec Bölüm 4, kritik bulgu).
	restartDone chan struct{}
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
	// Bu Start'ın kuşağını kaydet: kilit dışındayken (a.Start çalışırken)
	// araya giren bir Stop() ya da başka bir Start() gen'i artırır, biz de
	// yayınlama anında bunu fark ederiz.
	s.gen++
	myGen := s.gen
	s.mu.Unlock()

	a, err := factory(cfg.Kind)
	if err != nil {
		return err
	}
	if err := a.Start(ctx, cfg); err != nil {
		return err
	}

	s.mu.Lock()
	if s.gen != myGen {
		// Start tamamlanmadan Stop (ya da başka bir Start) araya girdi. Az
		// önce ayağa kaldırdığımız adaptörü ASLA yayınlama — sessizce kapat
		// ve iptal edildiğini bildir. Aksi hâlde çağıran "durduruldu"
		// sanırken tünel arka planda canlı kalır.
		s.mu.Unlock()
		_ = a.Stop()
		return ErrStartCancelled
	}
	s.adapter = a
	s.cfg = cfg
	s.running = true
	s.mu.Unlock()
	return nil
}

// Stop, tüneli kapatır ve sonraki yeniden doğuşları engeller. İdempotenttir.
//
// Uçuşta bir doRestart varsa (restartDone != nil) onun bitmesini bekler:
// doRestart, eski adaptörü zaten kilit dışında bırakmış olabilir ve
// TunFD'yi Dup etmek üzere a.Start çağırmak üzeredir. Bu bitmeden dönersek
// kabuk "tünel kapandı" bildirimini kullanıcıya gösterip tanıtıcıyı
// kapatabilir; doRestart de artık kapalı bir tanıtıcıyı Dup etmeye
// çalışır (Android'de panik/hata, iOS'ta ise "durdu" dendikten SONRA yeni
// bir el sıkışma başlayabilir). Bekleme sınırsız değildir: doRestart her
// çıkış yolunda (başarı/hata/iptal) restartDone'u kapatmayı garanti eder.
func (s *Supervisor) Stop() error {
	s.mu.Lock()
	// Kuşağı koşulsuz artır: hâlâ devam eden (henüz yayınlanmamış) bir
	// Start varsa onu geçersiz kılar; bkz. Start'taki gen kontrolü.
	s.gen++
	a := s.adapter
	s.adapter = nil
	s.running = false
	restartDone := s.restartDone
	s.mu.Unlock()

	if restartDone != nil {
		<-restartDone
	}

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

// Running, tünelin gerçekten çalışıp çalışmadığını döner. Başarısız bir
// yeniden doğuştan sonra s.adapter nil ve s.running false kalır; dikeccore
// bunu, ölü bir tüneli kabuğa "running" olarak bildirmemek için kullanır
// (spec Bölüm 4 — kullanıcı kısa bir takılma görmeli, sonsuz bir yalan
// "bağlı" durumu değil).
func (s *Supervisor) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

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

	done := make(chan struct{})
	s.mu.Lock()
	s.restartDone = done
	s.mu.Unlock()

	go s.doRestart(done)
}

func (s *Supervisor) doRestart(done chan struct{}) {
	// Kapanış sırası: önce restarting bayrağını indir (yeni bir OnRestart
	// tetiklenebilsin), sonra done'u kapat (Stop()'u bekletiyorsa serbest
	// bırak). ResumeAccept ise HER çıkış yolunda (başarı/hata/iptal)
	// çalışmalı — aksi hâlde OnPauseAccept ile duraklatılan limiter, bu
	// yeniden doğuş başarısız olursa sonsuza dek duraklamış kalır.
	defer close(done)
	defer s.restarting.Store(false)
	defer func() {
		if s.limiter != nil {
			s.limiter.ResumeAccept()
		}
	}()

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
	// ResumeAccept, yukarıdaki defer tarafından zaten çağrılacak; burada
	// tekrar etmiyoruz.
}
