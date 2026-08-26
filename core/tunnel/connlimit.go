package tunnel

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

var (
	// ErrLimitReached, eşzamanlı bağlantı tavanına ulaşıldığında döner.
	ErrLimitReached = errors.New("tunnel: bağlantı tavanına ulaşıldı")
	// ErrAcceptPaused, Watchdog Katman 2 müdahalesi sırasında döner.
	ErrAcceptPaused = errors.New("tunnel: yeni bağlantı kabulü duraklatıldı")
)

// DefaultMaxConns ve DefaultIdleTimeout, spec Bölüm 4'teki değerlerdir.
const (
	DefaultMaxConns    = 512
	DefaultIdleTimeout = 90 * time.Second
)

type connEntry struct {
	lastUse time.Time
	closeFn func()
}

// ConnHandle, tek bir bağlantının havuzdaki yerini temsil eder.
type ConnHandle struct {
	limiter  *ConnLimiter
	id       uint64
	released atomic.Bool
}

// Touch, bağlantının son kullanım zamanını günceller; idle toplayıcı bunu okur.
func (h *ConnHandle) Touch() {
	if h == nil || h.released.Load() {
		return
	}
	h.limiter.touch(h.id)
}

// Release, yuvayı serbest bırakır. İdempotenttir.
func (h *ConnHandle) Release() {
	if h == nil || !h.released.CompareAndSwap(false, true) {
		return
	}
	h.limiter.release(h.id)
}

// ConnLimiter, eşzamanlı bağlantı sayısını sınırlar ve boşta kalanları toplar.
type ConnLimiter struct {
	mu      sync.Mutex
	max     int
	idle    time.Duration
	paused  bool
	nextID  uint64
	entries map[uint64]*connEntry
	now     func() time.Time
}

func NewConnLimiter(max int, idle time.Duration) *ConnLimiter {
	return &ConnLimiter{
		max:     max,
		idle:    idle,
		entries: make(map[uint64]*connEntry, max),
		now:     time.Now,
	}
}

// SetClock, testlerde zamanı sabitlemek içindir. Üretimde çağrılmaz.
func (l *ConnLimiter) SetClock(f func() time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.now = f
}

// Acquire, bir yuva ayırır. closeFn, idle toplayıcı bağlantıyı kapatırken çağrılır.
func (l *ConnLimiter) Acquire(closeFn func()) (*ConnHandle, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.paused {
		return nil, ErrAcceptPaused
	}
	if len(l.entries) >= l.max {
		return nil, ErrLimitReached
	}

	l.nextID++
	id := l.nextID
	l.entries[id] = &connEntry{lastUse: l.now(), closeFn: closeFn}
	return &ConnHandle{limiter: l, id: id}, nil
}

func (l *ConnLimiter) touch(id uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.entries[id]; ok {
		e.lastUse = l.now()
	}
}

func (l *ConnLimiter) release(id uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, id)
}

// Active, şu anda ayrılmış yuva sayısını döner.
func (l *ConnLimiter) Active() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

// PauseAccept, yeni bağlantıları reddetmeye başlar. Mevcut bağlantılar etkilenmez.
func (l *ConnLimiter) PauseAccept() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.paused = true
}

func (l *ConnLimiter) ResumeAccept() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.paused = false
}

// ReapIdle, idle süresini aşmış bağlantıları kapatır ve kapatılan sayısını döner.
// closeFn çağrıları kilit dışında yapılır — kapatma geri çağrısı Acquire çağırabilir.
func (l *ConnLimiter) ReapIdle() int {
	l.mu.Lock()
	cutoff := l.now().Add(-l.idle)
	var toClose []func()
	for id, e := range l.entries {
		if e.lastUse.Before(cutoff) {
			toClose = append(toClose, e.closeFn)
			delete(l.entries, id)
		}
	}
	l.mu.Unlock()

	for _, fn := range toClose {
		if fn != nil {
			fn()
		}
	}
	return len(toClose)
}
