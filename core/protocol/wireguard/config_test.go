package wireguard

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// testKey, deterministik bir 32 baytlık anahtarı base64 ve hex olarak üretir.
// Elle yazılmış sabitler yerine bunu kullan — yazım hatası testi sessizce bozar.
func testKey(b byte) (b64, hexs string) {
	raw := bytes.Repeat([]byte{b}, 32)
	return base64.StdEncoding.EncodeToString(raw), hex.EncodeToString(raw)
}

func validConfig(t *testing.T) []byte {
	t.Helper()
	priv, _ := testKey(0x01)
	pub, _ := testKey(0x02)
	c := map[string]any{
		"private_key": priv,
		"addresses":   []string{"10.0.0.2/32"},
		"mtu":         1420,
		"peers": []map[string]any{{
			"public_key":  pub,
			"endpoint":    "203.0.113.5:51820",
			"allowed_ips": []string{"0.0.0.0/0", "::/0"},
		}},
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("test config marshal edilemedi: %v", err)
	}
	return raw
}

func TestParseAcceptsValidConfig(t *testing.T) {
	cfg, err := Parse(validConfig(t))
	if err != nil {
		t.Fatalf("Parse hata verdi: %v", err)
	}
	if len(cfg.Peers) != 1 {
		t.Fatalf("Peers uzunluğu = %d, beklenen 1", len(cfg.Peers))
	}
	if cfg.MTU != 1420 {
		t.Fatalf("MTU = %d, beklenen 1420", cfg.MTU)
	}
}

func TestUAPIConvertsKeysToHex(t *testing.T) {
	privB64, privHex := testKey(0x01)
	pubB64, pubHex := testKey(0x02)
	_ = privB64
	_ = pubB64

	cfg, err := Parse(validConfig(t))
	if err != nil {
		t.Fatalf("Parse hata verdi: %v", err)
	}
	uapi, err := cfg.UAPI()
	if err != nil {
		t.Fatalf("UAPI hata verdi: %v", err)
	}

	if !strings.Contains(uapi, "private_key="+privHex) {
		t.Fatalf("UAPI private_key hex içermiyor:\n%s", uapi)
	}
	if !strings.Contains(uapi, "public_key="+pubHex) {
		t.Fatalf("UAPI public_key hex içermiyor:\n%s", uapi)
	}
}

func TestUAPIIncludesAllowedIPsAndEndpoint(t *testing.T) {
	cfg, _ := Parse(validConfig(t))
	uapi, _ := cfg.UAPI()

	for _, want := range []string{
		"endpoint=203.0.113.5:51820",
		"allowed_ip=0.0.0.0/0",
		"allowed_ip=::/0",
		"replace_peers=true",
	} {
		if !strings.Contains(uapi, want) {
			t.Fatalf("UAPI %q içermiyor:\n%s", want, uapi)
		}
	}
}

func TestUAPIOmitsKeepaliveWhenZero(t *testing.T) {
	cfg, _ := Parse(validConfig(t))
	uapi, _ := cfg.UAPI()

	if strings.Contains(uapi, "persistent_keepalive_interval") {
		t.Fatalf("keepalive belirtilmediği halde UAPI'de görünüyor:\n%s", uapi)
	}
}

func TestUAPIIncludesKeepaliveWhenSet(t *testing.T) {
	cfg, _ := Parse(validConfig(t))
	cfg.Peers[0].KeepaliveSec = 25
	uapi, _ := cfg.UAPI()

	if !strings.Contains(uapi, "persistent_keepalive_interval=25") {
		t.Fatalf("UAPI keepalive içermiyor:\n%s", uapi)
	}
}

// Spec Bölüm 5: hata mesajı "hangi alan, ne bekleniyordu" söylemeli.
func TestParseRejectsMissingPrivateKeyWithFieldName(t *testing.T) {
	_, err := Parse([]byte(`{"peers":[]}`))
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("err = %v, beklenen ErrInvalidConfig", err)
	}
	if !strings.Contains(err.Error(), "private_key") {
		t.Fatalf("hata mesajı alan adını içermiyor: %v", err)
	}
}

func TestParseRejectsShortKeyWithByteCount(t *testing.T) {
	short := base64.StdEncoding.EncodeToString([]byte("kısa"))
	raw := []byte(`{"private_key":"` + short + `","peers":[]}`)

	_, err := Parse(raw)
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("err = %v, beklenen ErrInvalidConfig", err)
	}
	if !strings.Contains(err.Error(), "32") {
		t.Fatalf("hata mesajı beklenen bayt sayısını içermiyor: %v", err)
	}
}

func TestParseRejectsConfigWithoutPeers(t *testing.T) {
	priv, _ := testKey(0x01)
	raw := []byte(`{"private_key":"` + priv + `","peers":[]}`)

	_, err := Parse(raw)
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("err = %v, beklenen ErrInvalidConfig", err)
	}
	if !strings.Contains(err.Error(), "peers") {
		t.Fatalf("hata mesajı alan adını içermiyor: %v", err)
	}
}

func TestParseRejectsPeerWithoutAllowedIPs(t *testing.T) {
	priv, _ := testKey(0x01)
	pub, _ := testKey(0x02)
	raw := []byte(`{"private_key":"` + priv + `","peers":[{"public_key":"` + pub +
		`","endpoint":"203.0.113.5:51820","allowed_ips":[]}]}`)

	_, err := Parse(raw)
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("err = %v, beklenen ErrInvalidConfig", err)
	}
	if !strings.Contains(err.Error(), "allowed_ips") {
		t.Fatalf("hata mesajı alan adını içermiyor: %v", err)
	}
}

func TestParseRejectsMalformedJSON(t *testing.T) {
	if _, err := Parse([]byte(`{bozuk`)); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("err = %v, beklenen ErrInvalidConfig", err)
	}
}
