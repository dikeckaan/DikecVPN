//go:build linux || android

package wireguard

import "golang.zx2c4.com/wireguard/tun"

// defaultTUNFactory, Android'de VpnService'in verdiği dosya tanıtıcısından
// bir TUN cihazı kurar. FD'nin sahipliği wireguard-go'ya geçer.
func defaultTUNFactory(fd, mtu int) (tunDevice, error) {
	dev, _, err := tun.CreateUnmonitoredTUNFromFD(fd)
	if err != nil {
		return nil, err
	}
	return dev, nil
}
