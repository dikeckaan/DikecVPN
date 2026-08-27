package memory

import (
	"runtime/debug"
	"testing"
)

func TestApplyBudgetReturnsPreviousValues(t *testing.T) {
	// Testten çıkarken runtime'ı bozmadan bırak.
	origLimit := debug.SetMemoryLimit(-1)
	origGC := debug.SetGCPercent(-1)
	debug.SetGCPercent(origGC)
	t.Cleanup(func() {
		debug.SetMemoryLimit(origLimit)
		debug.SetGCPercent(origGC)
	})

	prevLimit, prevGC := ApplyBudget(64<<20, 50)
	if prevLimit != origLimit {
		t.Fatalf("prevLimit = %d, beklenen %d", prevLimit, origLimit)
	}
	if prevGC != origGC {
		t.Fatalf("prevGC = %d, beklenen %d", prevGC, origGC)
	}

	if got := debug.SetMemoryLimit(-1); got != 64<<20 {
		t.Fatalf("uygulanan limit = %d, beklenen %d", got, int64(64<<20))
	}
}

func TestDefaultsMatchSpec(t *testing.T) {
	if DefaultLimitBytes != 30<<20 {
		t.Fatalf("DefaultLimitBytes = %d, spec 30MB diyor", DefaultLimitBytes)
	}
	if DefaultGCPercent != 20 {
		t.Fatalf("DefaultGCPercent = %d, spec 20 diyor", DefaultGCPercent)
	}
}
