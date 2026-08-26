package logging

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestSnapshotBeforeWrapReturnsWrittenBytes(t *testing.T) {
	r := NewRing(32)
	fmt.Fprint(r, "merhaba")

	if got := string(r.Snapshot()); got != "merhaba" {
		t.Fatalf("Snapshot() = %q, beklenen %q", got, "merhaba")
	}
}

func TestRingDropsOldestBytesOnWrap(t *testing.T) {
	r := NewRing(8)
	fmt.Fprint(r, "ABCDEFGH") // tam dolu
	fmt.Fprint(r, "IJ")       // ilk iki bayt düşmeli

	got := string(r.Snapshot())
	if got != "CDEFGHIJ" {
		t.Fatalf("Snapshot() = %q, beklenen %q", got, "CDEFGHIJ")
	}
}

func TestWriteLargerThanRingKeepsOnlyTail(t *testing.T) {
	r := NewRing(4)
	fmt.Fprint(r, "ABCDEFGHIJ")

	got := string(r.Snapshot())
	if got != "GHIJ" {
		t.Fatalf("Snapshot() = %q, beklenen %q", got, "GHIJ")
	}
}

func TestSnapshotNeverExceedsCapacity(t *testing.T) {
	r := NewRing(64)
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(r, "satır %d\n", i)
	}
	if n := len(r.Snapshot()); n != 64 {
		t.Fatalf("Snapshot uzunluğu = %d, beklenen 64", n)
	}
}

func TestResetEmptiesRing(t *testing.T) {
	r := NewRing(16)
	fmt.Fprint(r, "veri")
	r.Reset()

	if got := len(r.Snapshot()); got != 0 {
		t.Fatalf("Reset sonrası Snapshot uzunluğu = %d, beklenen 0", got)
	}
}

func TestConcurrentWritesAreSafe(t *testing.T) {
	r := NewRing(1024)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				fmt.Fprint(r, strings.Repeat("x", 10))
			}
		}(i)
	}
	wg.Wait()

	if n := len(r.Snapshot()); n != 1024 {
		t.Fatalf("Snapshot uzunluğu = %d, beklenen 1024", n)
	}
}

func TestDefaultRingBytesMatchesSpec(t *testing.T) {
	if DefaultRingBytes != 256<<10 {
		t.Fatalf("DefaultRingBytes = %d, spec 256KB diyor", DefaultRingBytes)
	}
}
