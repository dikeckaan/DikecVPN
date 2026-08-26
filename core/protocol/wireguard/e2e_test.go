package wireguard

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/crypto/curve25519"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"

	"github.com/kaandikec/dikecvpn/core/protocol"
)

// genKeyPair, geçerli bir WireGuard anahtar çifti üretir (base64).
func genKeyPair(t *testing.T) (privB64, pubB64 string) {
	t.Helper()
	var priv [32]byte
	if _, err := rand.Read(priv[:]); err != nil {
		t.Fatalf("rastgele anahtar üretilemedi: %v", err)
	}
	// WireGuard clamping.
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64

	pub, err := curve25519.X25519(priv[:], curve25519.Basepoint)
	if err != nil {
		t.Fatalf("açık anahtar türetilemedi: %v", err)
	}
	return base64.StdEncoding.EncodeToString(priv[:]),
		base64.StdEncoding.EncodeToString(pub)
}

func toHex(t *testing.T, b64 string) string {
	t.Helper()
	h, err := decodeKey("test", b64)
	if err != nil {
		t.Fatalf("anahtar hex'e çevrilemedi: %v", err)
	}
	return h
}

// startServerPeer, netstack üzerinde bir WireGuard "sunucusu" ve onun
// arkasında bir HTTP servisi ayağa kaldırır.
func startServerPeer(t *testing.T, serverPriv, clientPub string, listenPort int) netip.Addr {
	t.Helper()

	serverIP := netip.MustParseAddr("10.7.0.1")
	tunDev, tnet, err := netstack.CreateNetTUN(
		[]netip.Addr{serverIP},
		[]netip.Addr{netip.MustParseAddr("1.1.1.1")},
		1420,
	)
	if err != nil {
		t.Fatalf("sunucu netstack TUN kurulamadı: %v", err)
	}

	dev := device.NewDevice(tunDev, conn.NewDefaultBind(),
		device.NewLogger(device.LogLevelSilent, "server "))
	t.Cleanup(dev.Close)

	uapi := fmt.Sprintf(
		"private_key=%s\nlisten_port=%d\nreplace_peers=true\n"+
			"public_key=%s\nreplace_allowed_ips=true\nallowed_ip=10.7.0.2/32\n",
		toHex(t, serverPriv), listenPort, toHex(t, clientPub),
	)
	if err := dev.IpcSet(uapi); err != nil {
		t.Fatalf("sunucu yapılandırılamadı: %v", err)
	}
	if err := dev.Up(); err != nil {
		t.Fatalf("sunucu açılamadı: %v", err)
	}

	ln, err := tnet.ListenTCP(&net.TCPAddr{Port: 8080})
	if err != nil {
		t.Fatalf("tünel içinde dinlenemedi: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "merhaba-tünel")
		}),
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })

	return serverIP
}

func TestWireGuardEndToEndCarriesTraffic(t *testing.T) {
	if testing.Short() {
		t.Skip("kısa modda uçtan uca test atlanır")
	}

	serverPriv, serverPub := genKeyPair(t)
	clientPriv, clientPub := genKeyPair(t)
	const listenPort = 51820

	serverIP := startServerPeer(t, serverPriv, clientPub, listenPort)

	// İstemci tarafını gerçek Adapter üzerinden kur; TUN'u netstack ile enjekte et.
	var clientNet *netstack.Net
	a := New()
	a.SetTUNFactory(func(fd, mtu int) (tunDevice, error) {
		dev, tnet, err := netstack.CreateNetTUN(
			[]netip.Addr{netip.MustParseAddr("10.7.0.2")},
			[]netip.Addr{netip.MustParseAddr("1.1.1.1")},
			mtu,
		)
		if err != nil {
			return nil, err
		}
		clientNet = tnet
		return dev, nil
	})

	raw, err := json.Marshal(Config{
		PrivateKey: clientPriv,
		Addresses:  []string{"10.7.0.2/32"},
		MTU:        1420,
		Peers: []Peer{{
			PublicKey:    serverPub,
			Endpoint:     fmt.Sprintf("127.0.0.1:%d", listenPort),
			AllowedIPs:   []string{"10.7.0.0/24"},
			KeepaliveSec: 1,
		}},
	})
	if err != nil {
		t.Fatalf("istemci config marshal edilemedi: %v", err)
	}

	if err := a.Start(context.Background(), protocol.Config{
		Kind: "wireguard", Raw: raw, TunFD: -1, MTU: 1420,
	}); err != nil {
		t.Fatalf("Adapter.Start hata verdi: %v", err)
	}
	t.Cleanup(func() { a.Stop() })

	if a.State() != protocol.StateRunning {
		t.Fatalf("State() = %v, beklenen StateRunning", a.State())
	}

	client := &http.Client{
		Transport: &http.Transport{DialContext: clientNet.DialContext},
		Timeout:   10 * time.Second,
	}

	url := fmt.Sprintf("http://%s:8080/", serverIP)
	var body []byte
	// El sıkışma birkaç yüz milisaniye sürebilir; kısa süre yeniden dene.
	deadline := time.Now().Add(15 * time.Second)
	for {
		resp, err := client.Get(url)
		if err == nil {
			body, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("tünel içinden istek başarısız: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}

	if string(body) != "merhaba-tünel" {
		t.Fatalf("gövde = %q, beklenen %q", string(body), "merhaba-tünel")
	}

	st := a.Stats()
	if st.RxBytes == 0 || st.TxBytes == 0 {
		t.Fatalf("sayaçlar boş: %+v", st)
	}
	if st.LastHandshakeUnixMs == 0 {
		t.Fatal("el sıkışma zamanı kaydedilmedi")
	}
}

func TestStopClosesTunnelAndZeroesStats(t *testing.T) {
	if testing.Short() {
		t.Skip("kısa modda uçtan uca test atlanır")
	}

	serverPriv, serverPub := genKeyPair(t)
	clientPriv, clientPub := genKeyPair(t)
	const listenPort = 51821

	startServerPeer(t, serverPriv, clientPub, listenPort)

	a := New()
	a.SetTUNFactory(func(fd, mtu int) (tunDevice, error) {
		dev, _, err := netstack.CreateNetTUN(
			[]netip.Addr{netip.MustParseAddr("10.7.0.2")},
			[]netip.Addr{netip.MustParseAddr("1.1.1.1")},
			mtu,
		)
		return dev, err
	})

	raw, _ := json.Marshal(Config{
		PrivateKey: clientPriv,
		Addresses:  []string{"10.7.0.2/32"},
		MTU:        1420,
		Peers: []Peer{{
			PublicKey:  serverPub,
			Endpoint:   fmt.Sprintf("127.0.0.1:%d", listenPort),
			AllowedIPs: []string{"10.7.0.0/24"},
		}},
	})

	if err := a.Start(context.Background(), protocol.Config{
		Kind: "wireguard", Raw: raw, TunFD: -1, MTU: 1420,
	}); err != nil {
		t.Fatalf("Start hata verdi: %v", err)
	}

	if err := a.Stop(); err != nil {
		t.Fatalf("Stop hata verdi: %v", err)
	}
	if a.State() != protocol.StateStopped {
		t.Fatalf("State() = %v, beklenen StateStopped", a.State())
	}
	if got := a.Stats(); got != (protocol.Stats{}) {
		t.Fatalf("Stop sonrası Stats() = %+v, beklenen sıfır", got)
	}
	if err := a.Health(); err == nil {
		t.Fatal("Stop sonrası Health() nil döndü")
	}
}
