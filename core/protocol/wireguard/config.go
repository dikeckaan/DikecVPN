// Package wireguard, WireGuard protokolünün protocol.Adapter uygulamasıdır.
package wireguard

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidConfig, yapılandırma doğrulaması başarısız olduğunda sarmalanır.
// Sarmalayan mesaj her zaman hangi alanın ne beklediğini söyler (spec Bölüm 5).
var ErrInvalidConfig = errors.New("wireguard: geçersiz yapılandırma")

// keyLen, WireGuard anahtarlarının bayt uzunluğudur.
const keyLen = 32

// Peer, tek bir WireGuard karşı tarafıdır.
type Peer struct {
	PublicKey    string   `json:"public_key"`
	PresharedKey string   `json:"preshared_key,omitempty"`
	Endpoint     string   `json:"endpoint"`
	AllowedIPs   []string `json:"allowed_ips"`
	// KeepaliveSec 0 ise UAPI'ye hiç yazılmaz; aralığı Adapter,
	// KeepalivePolicy üzerinden çalışma zamanında yönetir.
	KeepaliveSec int `json:"keepalive_sec,omitempty"`
}

// Config, normalize edilmiş WireGuard yapılandırmasıdır.
// Dart tarafı bu JSON'u üretir; çekirdek yalnızca bunu görür (spec Bölüm 5).
type Config struct {
	PrivateKey string   `json:"private_key"`
	Addresses  []string `json:"addresses"`
	DNS        []string `json:"dns,omitempty"`
	MTU        int      `json:"mtu,omitempty"`
	Peers      []Peer   `json:"peers"`
}

// decodeKey, base64 bir anahtarı hex'e çevirir ve uzunluğunu doğrular.
func decodeKey(field, b64 string) (string, error) {
	if b64 == "" {
		return "", fmt.Errorf("%w: %s alanı zorunlu, base64 kodlu %d baytlık anahtar bekleniyor",
			ErrInvalidConfig, field, keyLen)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", fmt.Errorf("%w: %s alanı geçerli base64 değil: %v",
			ErrInvalidConfig, field, err)
	}
	if len(raw) != keyLen {
		return "", fmt.Errorf("%w: %s alanı %d bayt olmalı, %d bayt çözüldü",
			ErrInvalidConfig, field, keyLen, len(raw))
	}
	return hex.EncodeToString(raw), nil
}

// Parse, ham JSON'u doğrulanmış bir Config'e çevirir.
func Parse(raw []byte) (Config, error) {
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return Config{}, fmt.Errorf("%w: JSON çözümlenemedi: %v", ErrInvalidConfig, err)
	}

	if _, err := decodeKey("private_key", c.PrivateKey); err != nil {
		return Config{}, err
	}
	if len(c.Peers) == 0 {
		return Config{}, fmt.Errorf("%w: peers alanı en az bir karşı taraf içermeli",
			ErrInvalidConfig)
	}

	for i, p := range c.Peers {
		if _, err := decodeKey(fmt.Sprintf("peers[%d].public_key", i), p.PublicKey); err != nil {
			return Config{}, err
		}
		if p.PresharedKey != "" {
			if _, err := decodeKey(fmt.Sprintf("peers[%d].preshared_key", i), p.PresharedKey); err != nil {
				return Config{}, err
			}
		}
		if p.Endpoint == "" {
			return Config{}, fmt.Errorf("%w: peers[%d].endpoint alanı zorunlu, host:port bekleniyor",
				ErrInvalidConfig, i)
		}
		if len(p.AllowedIPs) == 0 {
			return Config{}, fmt.Errorf("%w: peers[%d].allowed_ips en az bir CIDR içermeli",
				ErrInvalidConfig, i)
		}
	}

	return c, nil
}

// UAPI, wireguard-go'nun device.IpcSet çağrısına verilecek metni üretir.
func (c Config) UAPI() (string, error) {
	privHex, err := decodeKey("private_key", c.PrivateKey)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "private_key=%s\n", privHex)
	// listen_port=0: çekirdek rastgele bir port seçsin. Sabit port,
	// mobilde ağ geçişlerinde çakışma riski yaratır.
	b.WriteString("listen_port=0\n")
	b.WriteString("replace_peers=true\n")

	for i, p := range c.Peers {
		pubHex, err := decodeKey(fmt.Sprintf("peers[%d].public_key", i), p.PublicKey)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "public_key=%s\n", pubHex)

		if p.PresharedKey != "" {
			pskHex, err := decodeKey(fmt.Sprintf("peers[%d].preshared_key", i), p.PresharedKey)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&b, "preshared_key=%s\n", pskHex)
		}

		fmt.Fprintf(&b, "endpoint=%s\n", p.Endpoint)
		if p.KeepaliveSec > 0 {
			fmt.Fprintf(&b, "persistent_keepalive_interval=%d\n", p.KeepaliveSec)
		}
		b.WriteString("replace_allowed_ips=true\n")
		for _, ip := range p.AllowedIPs {
			fmt.Fprintf(&b, "allowed_ip=%s\n", ip)
		}
	}

	return b.String(), nil
}
