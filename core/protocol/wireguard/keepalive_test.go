package wireguard

import (
	"testing"
	"time"
)

func TestKeepaliveIntervalTable(t *testing.T) {
	p := DefaultKeepalivePolicy()

	cases := []struct {
		name     string
		screenOn bool
		idle     time.Duration
		want     int
	}{
		{"ekran açık, trafik var", true, 0, 25},
		{"ekran açık, uzun süre trafik yok", true, 30 * time.Minute, 25},
		{"ekran kapalı, yeni trafik", false, 10 * time.Second, 25},
		{"ekran kapalı, 2dk sınırının hemen altı", false, 119 * time.Second, 25},
		{"ekran kapalı, tam 2dk", false, 2 * time.Minute, 60},
		{"ekran kapalı, 5dk", false, 5 * time.Minute, 60},
		{"ekran kapalı, 10dk sınırının hemen altı", false, 599 * time.Second, 60},
		{"ekran kapalı, tam 10dk", false, 10 * time.Minute, 180},
		{"ekran kapalı, gece boyu", false, 8 * time.Hour, 180},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.Interval(tc.screenOn, tc.idle); got != tc.want {
				t.Fatalf("Interval(%v, %v) = %d, beklenen %d",
					tc.screenOn, tc.idle, got, tc.want)
			}
		})
	}
}

func TestDefaultPolicyMatchesSpec(t *testing.T) {
	p := DefaultKeepalivePolicy()
	if p.ActiveSec != 25 || p.IdleSec != 60 || p.DeepIdleSec != 180 {
		t.Fatalf("aralıklar = (%d, %d, %d), spec (25, 60, 180) diyor",
			p.ActiveSec, p.IdleSec, p.DeepIdleSec)
	}
	if p.IdleAfter != 2*time.Minute || p.DeepIdleAfter != 10*time.Minute {
		t.Fatalf("eşikler = (%v, %v), spec (2dk, 10dk) diyor",
			p.IdleAfter, p.DeepIdleAfter)
	}
}

// Negatif süre (saat geriye gitti) aktif aralığa düşmeli — asla uzun aralığa değil.
func TestNegativeIdleFallsBackToActive(t *testing.T) {
	p := DefaultKeepalivePolicy()
	if got := p.Interval(false, -time.Hour); got != 25 {
		t.Fatalf("Interval(false, -1h) = %d, beklenen 25", got)
	}
}
