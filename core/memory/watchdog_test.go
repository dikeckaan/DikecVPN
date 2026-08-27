package memory

import (
	"errors"
	"testing"
)

var errProbeFailedForTest = errors.New("test: probe başarısız")

type recordingHandler struct {
	reclaim, pause, restart, recovered int
}

func (h *recordingHandler) OnReclaim()     { h.reclaim++ }
func (h *recordingHandler) OnPauseAccept() { h.pause++ }
func (h *recordingHandler) OnRestart()     { h.restart++ }
func (h *recordingHandler) OnRecovered()   { h.recovered++ }

// newTestWatchdog, probe'un döndüreceği değeri testin değiştirebileceği
// bir watchdog kurar.
func newTestWatchdog() (*Watchdog, *int64, *recordingHandler) {
	var avail int64 = 100 << 20
	h := &recordingHandler{}
	w := NewWatchdog(
		FuncProbe(func() (int64, error) { return avail, nil }),
		DefaultThresholds(),
		h,
	)
	return w, &avail, h
}

func TestNormalMemoryTriggersNothing(t *testing.T) {
	w, avail, h := newTestWatchdog()
	*avail = 40 << 20

	if got := w.Tick(); got != LevelNormal {
		t.Fatalf("Tick() = %v, beklenen LevelNormal", got)
	}
	if h.reclaim+h.pause+h.restart != 0 {
		t.Fatalf("normal bellekte handler çağrıldı: %+v", h)
	}
}

func TestBelowReclaimThresholdCallsOnReclaim(t *testing.T) {
	w, avail, h := newTestWatchdog()
	*avail = 11 << 20 // 12MB eşiğinin altında

	if got := w.Tick(); got != LevelReclaim {
		t.Fatalf("Tick() = %v, beklenen LevelReclaim", got)
	}
	if h.reclaim != 1 {
		t.Fatalf("OnReclaim %d kez çağrıldı, beklenen 1", h.reclaim)
	}
	if h.pause != 0 {
		t.Fatalf("OnPauseAccept çağrılmamalıydı")
	}
}

// Seviye atlanarak yükselirse aradaki tüm eylemler tetiklenmelidir:
// bellek 40MB'den doğrudan 7MB'ye düşerse hem geri kazanım hem duraklatma gerekir.
func TestJumpToPauseLevelFiresBothActions(t *testing.T) {
	w, avail, h := newTestWatchdog()
	*avail = 7 << 20

	if got := w.Tick(); got != LevelPauseAccept {
		t.Fatalf("Tick() = %v, beklenen LevelPauseAccept", got)
	}
	if h.reclaim != 1 {
		t.Fatalf("OnReclaim %d kez çağrıldı, beklenen 1", h.reclaim)
	}
	if h.pause != 1 {
		t.Fatalf("OnPauseAccept %d kez çağrıldı, beklenen 1", h.pause)
	}
}

func TestBelowRestartThresholdCallsOnRestartAndResetsLevel(t *testing.T) {
	w, avail, h := newTestWatchdog()
	*avail = 5 << 20

	if got := w.Tick(); got != LevelRestart {
		t.Fatalf("Tick() = %v, beklenen LevelRestart", got)
	}
	if h.restart != 1 {
		t.Fatalf("OnRestart %d kez çağrıldı, beklenen 1", h.restart)
	}
	// Yeniden doğuş belleği boşaltır; watchdog temiz sayfadan devam etmeli.
	if w.Level() != LevelNormal {
		t.Fatalf("restart sonrası Level() = %v, beklenen LevelNormal", w.Level())
	}
}

// Eşiğin dibinde salınan bellek tekrar tekrar FreeOSMemory çağırmamalı.
func TestStayingAtSameLevelDoesNotRefireAction(t *testing.T) {
	w, avail, h := newTestWatchdog()
	*avail = 11 << 20

	w.Tick()
	w.Tick()
	w.Tick()

	if h.reclaim != 1 {
		t.Fatalf("OnReclaim %d kez çağrıldı, beklenen 1", h.reclaim)
	}
}

func TestRecoveryRequiresHysteresisMargin(t *testing.T) {
	w, avail, h := newTestWatchdog()
	*avail = 11 << 20
	w.Tick() // LevelReclaim

	// Eşiğin hemen üstü yeterli değil — histerezis marjı gerekir.
	*avail = 12<<20 + 1
	if got := w.Tick(); got != LevelReclaim {
		t.Fatalf("Tick() = %v, marj karşılanmadan normale dönmemeliydi", got)
	}
	if h.recovered != 0 {
		t.Fatalf("OnRecovered erken çağrıldı")
	}

	// Marj ile birlikte (12MB + 4MB) normale dönmeli.
	*avail = 17 << 20
	if got := w.Tick(); got != LevelNormal {
		t.Fatalf("Tick() = %v, beklenen LevelNormal", got)
	}
	if h.recovered != 1 {
		t.Fatalf("OnRecovered %d kez çağrıldı, beklenen 1", h.recovered)
	}
}

func TestProbeErrorKeepsCurrentLevel(t *testing.T) {
	h := &recordingHandler{}
	w := NewWatchdog(
		FuncProbe(func() (int64, error) { return 0, errProbeFailedForTest }),
		DefaultThresholds(),
		h,
	)

	if got := w.Tick(); got != LevelNormal {
		t.Fatalf("Tick() = %v, probe hatasında seviye korunmalıydı", got)
	}
	if h.restart != 0 {
		t.Fatalf("probe hatası yeniden doğuş tetikledi")
	}
}

func TestDefaultThresholdsMatchSpec(t *testing.T) {
	tr := DefaultThresholds()
	if tr.ReclaimBytes != 12<<20 {
		t.Fatalf("ReclaimBytes = %d, spec 12MB diyor", tr.ReclaimBytes)
	}
	if tr.PauseAcceptBytes != 8<<20 {
		t.Fatalf("PauseAcceptBytes = %d, spec 8MB diyor", tr.PauseAcceptBytes)
	}
	if tr.RestartBytes != 6<<20 {
		t.Fatalf("RestartBytes = %d, spec 6MB diyor", tr.RestartBytes)
	}
}
