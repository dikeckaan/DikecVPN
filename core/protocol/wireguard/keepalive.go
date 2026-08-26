package wireguard

import "time"

// KeepalivePolicy, spec Bölüm 6'daki adaptif keepalive kurallarıdır.
//
// Gerekçe: hücresel modem veri gönderdikten sonra saniyelerce yüksek güç
// durumunda kalır. Sabit 25 saniyelik keepalive, gece boyunca yüzlerce
// gereksiz radyo uyanması demektir. Trafik yokken aralığı uzatmanın maliyeti
// bir kerelik yeniden el sıkışma gecikmesidir.
type KeepalivePolicy struct {
	ActiveSec   int
	IdleSec     int
	DeepIdleSec int

	IdleAfter     time.Duration
	DeepIdleAfter time.Duration
}

func DefaultKeepalivePolicy() KeepalivePolicy {
	return KeepalivePolicy{
		ActiveSec:     25,
		IdleSec:       60,
		DeepIdleSec:   180,
		IdleAfter:     2 * time.Minute,
		DeepIdleAfter: 10 * time.Minute,
	}
}

// Interval, mevcut duruma uygun keepalive aralığını saniye olarak döner.
// Ekran açıksa kullanıcı her an trafik üretebilir; aralık kısaltılmaz.
func (p KeepalivePolicy) Interval(screenOn bool, sinceLastTraffic time.Duration) int {
	if screenOn || sinceLastTraffic < 0 {
		return p.ActiveSec
	}
	switch {
	case sinceLastTraffic >= p.DeepIdleAfter:
		return p.DeepIdleSec
	case sinceLastTraffic >= p.IdleAfter:
		return p.IdleSec
	default:
		return p.ActiveSec
	}
}
