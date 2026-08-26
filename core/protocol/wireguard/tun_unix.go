//go:build linux || android

package wireguard

import (
	"fmt"

	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/tun"
)

// defaultTUNFactory, Android'de VpnService'in verdiği dosya tanıtıcısından
// bir TUN cihazı kurar.
//
// FD KOPYALANIR — sahiplik wireguard-go'ya GEÇMEZ. Ayrıntı için
// tun_darwin.go'daki açıklamaya bak.
func defaultTUNFactory(fd, mtu int) (tunDevice, error) {
	dup, err := unix.Dup(fd)
	if err != nil {
		return nil, fmt.Errorf("wireguard: tun tanıtıcısı kopyalanamadı: %w", err)
	}

	dev, _, err := tun.CreateUnmonitoredTUNFromFD(dup)
	if err != nil {
		unix.Close(dup) // kopyayı sızdırma
		return nil, err
	}
	return dev, nil
}
