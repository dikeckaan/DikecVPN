// Package protocol, tüm tünel protokollerinin uyduğu ortak sözleşmeyi tanımlar.
// Üst katmanlar hangi protokolün çalıştığını bilmez; yalnızca Adapter'ı görür.
package protocol

import (
	"context"
	"errors"
)

// State, bir adaptörün yaşam döngüsündeki konumudur.
type State int32

const (
	StateStopped State = iota
	StateStarting
	StateRunning
	StateStopping
)

func (s State) String() string {
	switch s {
	case StateStopped:
		return "stopped"
	case StateStarting:
		return "starting"
	case StateRunning:
		return "running"
	case StateStopping:
		return "stopping"
	default:
		return "unknown"
	}
}

// Stats, arayüz katmanına gösterilecek sayaçlardır. Cihaz dışına çıkmaz.
type Stats struct {
	RxBytes int64
	TxBytes int64
	// LastHandshakeUnixMs, son başarılı el sıkışmanın zamanıdır. 0 = hiç olmadı.
	LastHandshakeUnixMs int64
}

// Config, bir adaptörü başlatmak için gereken her şeydir.
type Config struct {
	// Kind, registry'de kayıtlı protokol adıdır ("wireguard", "xray", ...).
	Kind string
	// Raw, protokole özgü normalize edilmiş yapılandırmadır (JSON).
	Raw []byte
	// TunFD, platform kabuğunun açtığı tun arayüzünün dosya tanıtıcısıdır.
	TunFD int
	MTU   int
}

// Adapter, tek bir tünel protokolünün uygulamasıdır.
type Adapter interface {
	Name() string
	// Start, tünel kurulana kadar bloklar. ctx iptal edilirse temiz döner.
	Start(ctx context.Context, cfg Config) error
	// Stop, idempotenttir; zaten durmuşsa nil döner.
	Stop() error
	Stats() Stats
	// Health, tünel sağlıklıysa nil döner. Aktif yoklama yapmaz —
	// yalnızca mevcut duruma bakar (spec Bölüm 6, pasif sağlık tespiti).
	Health() error
}

// ErrUnknownKind, kayıtlı olmayan bir protokol istendiğinde döner.
var ErrUnknownKind = errors.New("protocol: bilinmeyen protokol")
