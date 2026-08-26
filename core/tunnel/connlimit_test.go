package tunnel

import (
	"errors"
	"testing"
	"time"
)

func TestAcquireFailsAtLimit(t *testing.T) {
	l := NewConnLimiter(2, time.Minute)

	if _, err := l.Acquire(func() {}); err != nil {
		t.Fatalf("1. Acquire hata verdi: %v", err)
	}
	if _, err := l.Acquire(func() {}); err != nil {
		t.Fatalf("2. Acquire hata verdi: %v", err)
	}
	if _, err := l.Acquire(func() {}); !errors.Is(err, ErrLimitReached) {
		t.Fatalf("3. Acquire err = %v, beklenen ErrLimitReached", err)
	}
	if l.Active() != 2 {
		t.Fatalf("Active() = %d, beklenen 2", l.Active())
	}
}

func TestReleaseFreesSlot(t *testing.T) {
	l := NewConnLimiter(1, time.Minute)

	h, err := l.Acquire(func() {})
	if err != nil {
		t.Fatalf("Acquire hata verdi: %v", err)
	}
	h.Release()

	if l.Active() != 0 {
		t.Fatalf("Release sonrası Active() = %d, beklenen 0", l.Active())
	}
	if _, err := l.Acquire(func() {}); err != nil {
		t.Fatalf("Release sonrası Acquire hata verdi: %v", err)
	}
}

func TestReleaseIsIdempotent(t *testing.T) {
	l := NewConnLimiter(1, time.Minute)
	h, _ := l.Acquire(func() {})
	h.Release()
	h.Release() // ikinci çağrı sayacı bozmamalı

	if l.Active() != 0 {
		t.Fatalf("Active() = %d, beklenen 0", l.Active())
	}
}

func TestPauseAcceptBlocksNewConnections(t *testing.T) {
	l := NewConnLimiter(10, time.Minute)
	l.PauseAccept()

	if _, err := l.Acquire(func() {}); !errors.Is(err, ErrAcceptPaused) {
		t.Fatalf("err = %v, beklenen ErrAcceptPaused", err)
	}

	l.ResumeAccept()
	if _, err := l.Acquire(func() {}); err != nil {
		t.Fatalf("ResumeAccept sonrası Acquire hata verdi: %v", err)
	}
}

func TestReapIdleClosesStaleConnectionsOnly(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewConnLimiter(10, 90*time.Second)
	l.SetClock(func() time.Time { return now })

	stale, _ := l.Acquire(func() {})
	fresh, _ := l.Acquire(func() {})
	_ = stale

	now = now.Add(100 * time.Second)
	fresh.Touch() // taze olan dokunuldu, saati şimdiye çekildi

	closed := l.ReapIdle()
	if closed != 1 {
		t.Fatalf("ReapIdle() = %d, beklenen 1", closed)
	}
	if l.Active() != 1 {
		t.Fatalf("Active() = %d, beklenen 1", l.Active())
	}
}

func TestReapIdleInvokesCloseCallback(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewConnLimiter(10, 90*time.Second)
	l.SetClock(func() time.Time { return now })

	closedCount := 0
	l.Acquire(func() { closedCount++ })

	now = now.Add(100 * time.Second)
	l.ReapIdle()

	if closedCount != 1 {
		t.Fatalf("close callback %d kez çağrıldı, beklenen 1", closedCount)
	}
}
