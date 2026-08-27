package tunnel

import (
	"errors"
	"sync"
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

// Regression test: concurrent Touch and Release on same handle
// Tests that the released flag is safely accessed with no data races.
func TestConcurrentTouchAndRelease(t *testing.T) {
	l := NewConnLimiter(10, time.Minute)
	h, _ := l.Acquire(func() {})

	var wg sync.WaitGroup
	wg.Add(2)

	// Reader goroutine: calls Touch in a loop
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			h.Touch()
		}
	}()

	// Writer goroutine: calls Release once
	go func() {
		defer wg.Done()
		h.Release()
	}()

	wg.Wait()

	// Verify final state: exactly one connection released
	if l.Active() != 0 {
		t.Fatalf("After concurrent Touch/Release: Active() = %d, beklenen 0", l.Active())
	}
}

// Regression test: multiple concurrent Release calls on same handle
// Tests that Release is idempotent even under concurrent calls.
func TestConcurrentReleaseIsExactlyOnce(t *testing.T) {
	l := NewConnLimiter(10, time.Minute)
	h, _ := l.Acquire(func() {})

	var wg sync.WaitGroup
	// Spawn 10 goroutines, all calling Release
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.Release()
		}()
	}

	wg.Wait()

	// Verify final state: exactly one connection released, no double-delete
	if l.Active() != 0 {
		t.Fatalf("After 10 concurrent Release calls: Active() = %d, beklenen 0", l.Active())
	}
}
