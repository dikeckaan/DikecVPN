// Package dikeccore, gomobile bind ile Android (AAR) ve iOS (xcframework)
// tarafına açılan tek yüzeydir.
//
// gomobile tip kısıtı: dışa açık imzalar yalnızca string, int, int64, bool,
// []byte, error ve arayüz kullanabilir. Durum JSON string olarak geçer.
package dikeccore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	_ "github.com/kaandikec/dikecvpn/core/protocol/wireguard" // registry kaydı

	"github.com/kaandikec/dikecvpn/core/logging"
	"github.com/kaandikec/dikecvpn/core/memory"
	"github.com/kaandikec/dikecvpn/core/protocol"
	"github.com/kaandikec/dikecvpn/core/tunnel"
)

// MemoryProbe, platform tarafının kalan belleği bildirmesini sağlar.
// iOS'ta Swift bunu os_proc_available_memory() ile uygular.
// Android'de uygulanmazsa RuntimeProbe'a düşülür.
type MemoryProbe interface {
	AvailableBytes() int64
}

// startRequest, kabuktan gelen yapılandırma zarfıdır.
type startRequest struct {
	Kind   string          `json:"kind"`
	MTU    int             `json:"mtu"`
	Config json.RawMessage `json:"config"`
}

type statsPayload struct {
	State               string `json:"state"`
	RxBytes             int64  `json:"rx_bytes"`
	TxBytes             int64  `json:"tx_bytes"`
	LastHandshakeUnixMs int64  `json:"last_handshake_unix_ms"`
	Restarts            int64  `json:"restarts"`
}

// ErrStartCancelled, bir Start çağrısı tamamlanmadan bir Stop() (ya da daha
// yeni bir Start()) araya girdiğinde döner. Bu durumda Start, ayağa
// kaldırdığı gerçek tüneli kendi kapatır — çağıran hiçbir zaman "running"
// göremez.
var ErrStartCancelled = errors.New("dikeccore: başlatma iptal edildi")

var (
	mu       sync.Mutex
	sup      *tunnel.Supervisor
	limiter  *tunnel.ConnLimiter
	ring     *logging.Ring
	watchdog *memory.Watchdog
	wdCancel context.CancelFunc
	extProbe MemoryProbe
	screenOn = true
	// gen, paket düzeyindeki tünel durumunun "sahiplik kuşağı"dır. Start,
	// s.Start(ctx, cfg) kilit dışında (yavaşça) çalışırken bir Stop() gen'i
	// artırırsa, Start bunu fark edip az önce ayağa kaldırdığı gerçek
	// tüneli sızdırmadan kapatır — core/protocol/wireguard/adapter.go'daki
	// nesil sayacıyla aynı desen.
	gen uint64
)

// SetMemoryProbe, platform bellek ölçümünü enjekte eder.
// Start'tan ÖNCE çağrılmalıdır; nil geçmek yerleşik tahmine döner.
func SetMemoryProbe(p MemoryProbe) {
	mu.Lock()
	defer mu.Unlock()
	extProbe = p
}

// SetScreenState, ekran durumunu bildirir. Keepalive aralığını etkiler.
func SetScreenState(on bool) {
	mu.Lock()
	screenOn = on
	s := sup
	mu.Unlock()

	if s == nil {
		return
	}
	if a, ok := s.Adapter().(interface{ SetScreenState(bool) }); ok {
		a.SetScreenState(on)
	}
}

// Start, tüneli açar. tunFD, platform kabuğunun sahip olduğu dosya
// tanıtıcısıdır; çekirdek onu kapatmaz.
func Start(cfgJSON string, tunFD int) error {
	var req startRequest
	if err := json.Unmarshal([]byte(cfgJSON), &req); err != nil {
		return fmt.Errorf("dikeccore: JSON çözümlenemedi: %w", err)
	}
	if req.Kind == "" {
		return fmt.Errorf("dikeccore: kind alanı zorunlu")
	}

	mu.Lock()
	if sup != nil {
		mu.Unlock()
		return tunnel.ErrAlreadyRunning
	}

	// Katman 1: bütçeyi uygula.
	memory.ApplyBudget(memory.DefaultLimitBytes, memory.DefaultGCPercent)

	ring = logging.NewRing(logging.DefaultRingBytes)
	limiter = tunnel.NewConnLimiter(tunnel.DefaultMaxConns, tunnel.DefaultIdleTimeout)
	s := tunnel.NewSupervisor(limiter)

	probe := memoryProbeLocked()
	watchdog = memory.NewWatchdog(probe, memory.DefaultThresholds(), s)

	sup = s
	// Bu Start çağrısının kuşağını damgala. s.Start aşağıda kilit dışında
	// (yavaş) çalışırken eşzamanlı bir Stop() gen'i artırırsa, bu çağrı
	// artık geçersizdir ve aşağıdaki kontroller bunu tespit eder.
	gen++
	myGen := gen
	onScreen := screenOn
	mu.Unlock()

	cfg := protocol.Config{
		Kind:  req.Kind,
		Raw:   []byte(req.Config),
		TunFD: tunFD,
		MTU:   req.MTU,
	}

	if err := s.Start(context.Background(), cfg); err != nil {
		mu.Lock()
		// Yalnızca hâlâ bu çağrının kuşağındaysak temizle — aksi halde
		// aradan geçen daha yeni bir Start()'ın durumunu eziyoruz.
		if gen == myGen {
			sup = nil
			watchdog = nil
		}
		mu.Unlock()
		return err
	}

	if a, ok := s.Adapter().(interface{ SetLogWriter(io.Writer) }); ok {
		mu.Lock()
		r := ring
		mu.Unlock()
		a.SetLogWriter(r)
	}
	if a, ok := s.Adapter().(interface{ SetScreenState(bool) }); ok {
		a.SetScreenState(onScreen)
	}

	// Katman 2: watchdog'u başlat. 2 saniyelik aralık, pil maliyeti ihmal
	// edilebilir düzeyde kalırken eşik aşımını yeterince erken yakalar.
	ctx, cancel := context.WithCancel(context.Background())
	mu.Lock()
	if gen != myGen {
		// Bu Start, s.Start tamamlanmadan önce bir Stop() (ya da daha yeni
		// bir Start()) tarafından geçersiz kılındı. sup/watchdog artık bize
		// ait değil — onlara dokunmadan, az önce gerçekten ayağa
		// kaldırdığımız tüneli burada kapatıyoruz. Aksi halde çağıran
		// tarafın haberi olmadan arka planda canlı bir tünel kalır.
		mu.Unlock()
		cancel()
		_ = s.Stop()
		return ErrStartCancelled
	}
	wdCancel = cancel
	w := watchdog
	mu.Unlock()
	// Savunma amaçlı nil kontrolü: asıl düzeltme yukarıdaki kuşak
	// kontrolüdür, bu yalnızca ek bir güvenlik katmanıdır.
	if w != nil {
		go w.Run(ctx, 2*time.Second)
	}

	return nil
}

// memoryProbeLocked, mu tutulurken çağrılmalıdır.
func memoryProbeLocked() memory.Probe {
	if extProbe != nil {
		p := extProbe
		return memory.FuncProbe(func() (int64, error) {
			return p.AvailableBytes(), nil
		})
	}
	return memory.RuntimeProbe{LimitBytes: memory.DefaultLimitBytes}
}

// Stop, tüneli kapatır. İdempotenttir.
func Stop() error {
	mu.Lock()
	// Kuşağı ilk iş olarak artır: uçuştaki herhangi bir Start(), s.Start
	// tamamlandığında bunu görüp kendi yayınladığı durumu geçersiz sayacak.
	gen++
	s := sup
	cancel := wdCancel
	sup = nil
	wdCancel = nil
	watchdog = nil
	mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if s == nil {
		return nil
	}
	return s.Stop()
}

// StatsJSON, mevcut durumu JSON olarak döner. Her koşulda geçerli JSON üretir.
//
// s.Running() ayrıca kontrol edilir: doRestart kalıcı olarak başarısız
// olursa s.adapter nil ve s.running false kalır, ama sup paket değişkeni
// hâlâ dolu olabilir. Yalnızca sup != nil'e bakmak, ölü bir tüneli sonsuza
// dek "running" olarak bildirir — spec Bölüm 4'ün tam tersi: kullanıcı kısa
// bir takılma yerine hiçbir şey görmez, kabuk ise bağlı olduklarını sanır.
func StatsJSON() string {
	mu.Lock()
	s := sup
	mu.Unlock()

	p := statsPayload{State: "stopped"}
	if s != nil {
		p.Restarts = s.Restarts()
		if s.Running() {
			st := s.Stats()
			p.State = "running"
			p.RxBytes = st.RxBytes
			p.TxBytes = st.TxBytes
			p.LastHandshakeUnixMs = st.LastHandshakeUnixMs
		}
	}

	out, err := json.Marshal(p)
	if err != nil {
		return `{"state":"error"}`
	}
	return string(out)
}

// Restarts, kontrollü yeniden doğuş sayısını döner.
func Restarts() int64 {
	mu.Lock()
	s := sup
	mu.Unlock()
	if s == nil {
		return 0
	}
	return s.Restarts()
}

// LogSnapshot, ring buffer'daki logları döner.
func LogSnapshot() string {
	mu.Lock()
	r := ring
	mu.Unlock()
	if r == nil {
		return ""
	}
	return string(r.Snapshot())
}

// tickWatchdogForTest, testlerin watchdog'u zamanlayıcı beklemeden
// tetiklemesini sağlar. Üretim kodundan çağrılmaz.
func tickWatchdogForTest() {
	mu.Lock()
	w := watchdog
	mu.Unlock()
	if w != nil {
		w.Tick()
	}
}
