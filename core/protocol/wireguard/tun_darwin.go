//go:build darwin || ios

package wireguard

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/tun"
)

// defaultTUNFactory, iOS'ta NEPacketTunnelProvider'ın sağladığı utun
// dosya tanıtıcısını sarmalar.
//
// FD KOPYALANIR. wireguard-go, device.Close() çağrıldığında sarmaladığı
// dosyayı kapatır; orijinali verseydik platformun tanıtıcısı da ölürdü ve
// spec Bölüm 4'ün Katman 3'ü (tun arayüzünü koruyarak yeniden doğuş)
// imkânsız hale gelirdi. Kopyayı wireguard-go kapatır, orijinali kabuk yönetir.
func defaultTUNFactory(fd, mtu int) (tunDevice, error) {
	dup, err := unix.Dup(fd)
	if err != nil {
		return nil, fmt.Errorf("wireguard: tun tanıtıcısı kopyalanamadı: %w", err)
	}

	f := os.NewFile(uintptr(dup), "utun")
	dev, err := tun.CreateTUNFromFile(f, mtu)
	if err != nil {
		f.Close() // kopyayı sızdırma
		return nil, err
	}
	return dev, nil
}
