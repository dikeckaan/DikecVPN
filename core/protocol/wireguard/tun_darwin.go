//go:build darwin || ios

package wireguard

import (
	"os"

	"golang.zx2c4.com/wireguard/tun"
)

// defaultTUNFactory, iOS'ta NEPacketTunnelProvider'ın sağladığı utun
// dosya tanıtıcısını sarmalar.
func defaultTUNFactory(fd, mtu int) (tunDevice, error) {
	f := os.NewFile(uintptr(fd), "utun")
	dev, err := tun.CreateTUNFromFile(f, mtu)
	if err != nil {
		return nil, err
	}
	return dev, nil
}
