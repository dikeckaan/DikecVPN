package memory

import (
	"context"
	"sync"
	"time"
)

// Level, watchdog'un mevcut müdahale seviyesidir. Sıralı bir ölçektir:
// büyük değer daha ağır müdahale demektir.
type Level int

const (
	LevelNormal Level = iota
	LevelReclaim
	LevelPauseAccept
	LevelRestart
)

func (l Level) String() string {
	switch l {
	case LevelNormal:
		return "normal"
	case LevelReclaim:
		return "reclaim"
	case LevelPauseAccept:
		return "pause-accept"
	case LevelRestart:
		return "restart"
	default:
		return "unknown"
	}
}

// Thresholds, spec Bölüm 4'teki kalan-bellek eşikleridir.
type Thresholds struct {
	ReclaimBytes     int64
	PauseAcceptBytes int64
	RestartBytes     int64
	// RecoveryMarginBytes, bir seviyeden inerken aranan ek boşluktur.
	// Eşiğin dibinde salınan belleğin sürekli müdahale tetiklemesini önler.
	RecoveryMarginBytes int64
}

func DefaultThresholds() Thresholds {
	return Thresholds{
		ReclaimBytes:        12 << 20,
		PauseAcceptBytes:    8 << 20,
		RestartBytes:        6 << 20,
		RecoveryMarginBytes: 4 << 20,
	}
}

// Handler, watchdog'un tetiklediği eylemleri uygular.
// Uygulaması tunnel.Supervisor'dadır (Task 9).
type Handler interface {
	// OnReclaim: boştaki belleği OS'a iade et, idle bağlantıları kes,
	// DNS önbelleğini boşalt.
	OnReclaim()
	// OnPauseAccept: yeni bağlantı kabulünü durdur.
	OnPauseAccept()
	// OnRestart: Katman 3 — çekirdeği tun FD'sini koruyarak yeniden kur.
	OnRestart()
	// OnRecovered: bellek normale döndü, duraklatmayı kaldır.
	OnRecovered()
}

// Watchdog, kalan belleği izler ve eşik aşımlarında kademeli müdahale eder.
type Watchdog struct {
	mu    sync.Mutex
	probe Probe
	thr   Thresholds
	h     Handler
	level Level
}

func NewWatchdog(p Probe, t Thresholds, h Handler) *Watchdog {
	return &Watchdog{probe: p, thr: t, h: h, level: LevelNormal}
}

// Level, mevcut müdahale seviyesini döner.
func (w *Watchdog) Level() Level {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.level
}

// classify, kalan belleğe karşılık gelen seviyeyi döner.
func (w *Watchdog) classify(avail int64) Level {
	switch {
	case avail < w.thr.RestartBytes:
		return LevelRestart
	case avail < w.thr.PauseAcceptBytes:
		return LevelPauseAccept
	case avail < w.thr.ReclaimBytes:
		return LevelReclaim
	default:
		return LevelNormal
	}
}

// floorFor, bir seviyeden aşağı inebilmek için gereken kalan-bellek tabanıdır.
func (w *Watchdog) floorFor(l Level) int64 {
	switch l {
	case LevelReclaim:
		return w.thr.ReclaimBytes + w.thr.RecoveryMarginBytes
	case LevelPauseAccept:
		return w.thr.PauseAcceptBytes + w.thr.RecoveryMarginBytes
	case LevelRestart:
		return w.thr.RestartBytes + w.thr.RecoveryMarginBytes
	default:
		return 0
	}
}

// Tick, tek bir ölçüm ve müdahale adımıdır. Testler bunu doğrudan çağırır;
// üretimde Run tarafından periyodik çağrılır.
func (w *Watchdog) Tick() Level {
	avail, err := w.probe.AvailableBytes()
	if err != nil {
		// Ölçemiyorsak müdahale etmeyiz. Yanlış bir yeniden doğuş,
		// ölçememekten daha zararlıdır.
		return w.Level()
	}

	w.mu.Lock()
	target := w.classify(avail)
	current := w.level

	if target > current {
		// Yükseliş: aradaki her seviyenin eylemi sırayla tetiklenecek.
		// Hangi seviyelerin tetikleneceğini burada, kilit tutulurken
		// topluyoruz; asıl çağrılar kilit bırakıldıktan SONRA yapılır (aşağı
		// bakın) — OnReclaim gibi eylemler onlarca-yüzlerce ms sürebilir
		// (ör. debug.FreeOSMemory ile durdur-dünyayı GC) ve bunu w.mu
		// tutarken yapmak, watchdog'un bir sonraki Tick()'ini tam da bellek
		// en kısıtlı olduğu anda geciktirir.
		var toFire []Level
		for l := current + 1; l <= target; l++ {
			toFire = append(toFire, l)
		}
		if target == LevelRestart {
			// Yeniden doğuş belleği boşaltır; temiz sayfadan devam et.
			w.level = LevelNormal
		} else {
			w.level = target
		}
		w.mu.Unlock()

		for _, l := range toFire {
			w.fire(l)
		}
		// Tick, gerçekleşen en yüksek olayı döner (target), watchdog'un
		// restart sonrası sıfırladığı iç seviyeyi değil — çağıran "ne oldu"
		// bilmek ister, Level() ise "şimdi ne durumdayız" sorusuna cevap verir.
		return target
	}

	if target < current && avail >= w.floorFor(current) {
		w.level = target
		if target == LevelNormal {
			w.mu.Unlock()
			w.h.OnRecovered()
			return LevelNormal
		}
	}

	result := w.level
	w.mu.Unlock()
	return result
}

// fire, tek bir seviyenin eylemini çalıştırır. w.mu tutulmadan çağrılır: bu
// sayede OnReclaim gibi uzun sürebilecek eylemler watchdog'un bir sonraki
// Tick()'ini bloklamaz. Durum güncellemesi (w.level) her zaman kilit
// tutulurken, fire() çağrılmadan önce yapılmış olur.
func (w *Watchdog) fire(l Level) {
	switch l {
	case LevelReclaim:
		w.h.OnReclaim()
	case LevelPauseAccept:
		w.h.OnPauseAccept()
	case LevelRestart:
		w.h.OnRestart()
	}
}

// Run, watchdog'u verilen aralıkla çalıştırır ve ctx iptal edilene kadar bloklar.
// Aralık spec Bölüm 6 gereği kısa tutulmamalıdır — 2 saniye iyi bir dengedir.
func (w *Watchdog) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.Tick()
		}
	}
}
