//go:build soak

// Package soak, uzun süreli bellek davranışını doğrular.
// Normal `go test ./...` koşusunda derlenmez; yalnızca -tags soak ile çalışır.
package soak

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
	"os"
	"runtime/metrics"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/curve25519"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/netstack"

	"github.com/kaandikec/dikecvpn/core/memory"
	"github.com/kaandikec/dikecvpn/core/protocol"
	wg "github.com/kaandikec/dikecvpn/core/protocol/wireguard"
)

func envDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

func envFloat(key string, def float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}

// inUseBytes, Go runtime'ının işletim sisteminden tuttuğu belleği döner.
func inUseBytes() int64 {
	s := []metrics.Sample{
		{Name: "/memory/classes/total:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
	}
	metrics.Read(s)
	return int64(s[0].Value.Uint64()) - int64(s[1].Value.Uint64())
}

func genKeyPair(t *testing.T) (privB64, pubB64 string) {
	t.Helper()
	var priv [32]byte
	if _, err := rand.Read(priv[:]); err != nil {
		t.Fatalf("anahtar üretilemedi: %v", err)
	}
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

func b64ToHex(t *testing.T, b64 string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("base64 çözülemedi: %v", err)
	}
	return fmt.Sprintf("%x", raw)
}

func startServer(t *testing.T, serverPriv, clientPub string, port int) netip.Addr {
	t.Helper()
	serverIP := netip.MustParseAddr("10.9.0.1")

	tunDev, tnet, err := netstack.CreateNetTUN(
		[]netip.Addr{serverIP},
		[]netip.Addr{netip.MustParseAddr("1.1.1.1")},
		1420,
	)
	if err != nil {
		t.Fatalf("sunucu TUN kurulamadı: %v", err)
	}

	dev := device.NewDevice(tunDev, conn.NewDefaultBind(),
		device.NewLogger(device.LogLevelSilent, "soak-server "))
	t.Cleanup(dev.Close)

	uapi := fmt.Sprintf(
		"private_key=%s\nlisten_port=%d\nreplace_peers=true\n"+
			"public_key=%s\nreplace_allowed_ips=true\nallowed_ip=10.9.0.2/32\n",
		b64ToHex(t, serverPriv), port, b64ToHex(t, clientPub),
	)
	if err := dev.IpcSet(uapi); err != nil {
		t.Fatalf("sunucu yapılandırılamadı: %v", err)
	}
	if err := dev.Up(); err != nil {
		t.Fatalf("sunucu açılamadı: %v", err)
	}

	ln, err := tnet.ListenTCP(&net.TCPAddr{Port: 8080})
	if err != nil {
		t.Fatalf("dinlenemedi: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	// 64KB gövde: gerçek trafiğe benzer bir yük üretir.
	payload := make([]byte, 64*1024)
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write(payload)
		}),
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })

	return serverIP
}

// TestSoakMemoryStaysFlat, sürekli trafik altında bellek eğrisinin düz
// kaldığını doğrular. Spec Bölüm 4: bu test geçmeden v1.0'a geçilmez.
func TestSoakMemoryStaysFlat(t *testing.T) {
	duration := envDuration("SOAK_DURATION", time.Hour)
	maxGrowthPct := envFloat("SOAK_MAX_GROWTH_PCT", 15)

	memory.ApplyBudget(memory.DefaultLimitBytes, memory.DefaultGCPercent)

	serverPriv, serverPub := genKeyPair(t)
	clientPriv, clientPub := genKeyPair(t)
	const port = 51900

	serverIP := startServer(t, serverPriv, clientPub, port)

	var clientNet *netstack.Net
	a := wg.New()
	a.SetTUNFactory(func(fd, mtu int) (tun.Device, error) {
		dev, tnet, err := netstack.CreateNetTUN(
			[]netip.Addr{netip.MustParseAddr("10.9.0.2")},
			[]netip.Addr{netip.MustParseAddr("1.1.1.1")},
			mtu,
		)
		if err != nil {
			return nil, err
		}
		clientNet = tnet
		return dev, nil
	})

	raw, _ := json.Marshal(wg.Config{
		PrivateKey: clientPriv,
		Addresses:  []string{"10.9.0.2/32"},
		MTU:        1420,
		Peers: []wg.Peer{{
			PublicKey:  serverPub,
			Endpoint:   fmt.Sprintf("127.0.0.1:%d", port),
			AllowedIPs: []string{"10.9.0.0/24"},
		}},
	})

	if err := a.Start(context.Background(), protocol.Config{
		Kind: "wireguard", Raw: raw, TunFD: -1, MTU: 1420,
	}); err != nil {
		t.Fatalf("tünel başlatılamadı: %v", err)
	}
	t.Cleanup(func() { a.Stop() })

	client := &http.Client{
		Transport: &http.Transport{
			DialContext:     clientNet.DialContext,
			MaxIdleConns:    8,
			IdleConnTimeout: 30 * time.Second,
		},
		Timeout: 20 * time.Second,
	}
	url := fmt.Sprintf("http://%s:8080/", serverIP)

	stop := make(chan struct{})
	defer close(stop)

	// success ve bytesTotal, örnekleme döngüsüyle eşzamanlı okunur —
	// atomic olmaları şart.
	var success atomic.Int64
	var bytesTotal atomic.Int64

	// Trafik üreticisi: sürekli indirme. Hata durumunda sonsuza dek 500ms
	// uyuyup devam eder — bu yüzden aşağıdaki canlılık denetimi şart:
	// tünel ölse bile bu döngü asla durmaz, yalnızca sayaçlar ilerlemeyi
	// bırakır.
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			resp, err := client.Get(url)
			if err != nil {
				time.Sleep(500 * time.Millisecond)
				continue
			}
			n, _ := io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			success.Add(1)
			bytesTotal.Add(n)
		}
	}()

	// Isınma: ilk dakikada havuzlar ve bağlantılar oturur.
	warmup := time.Minute
	if duration < 10*time.Minute {
		warmup = duration / 10
	}
	time.Sleep(warmup)

	// baseline, örnekleme döngüsü başlamadan hemen önceki kümülatif
	// başarı sayacıdır — ilk çeyreğin artışını hesaplamak için gereken
	// "önceki" referans noktası budur (aşağıdaki quartileDelta'ya bak).
	baseline := success.Load()

	var samples []int64
	var reqSamples []int64
	sampleInterval := 30 * time.Second
	deadline := time.Now().Add(duration)

	for time.Now().Before(deadline) {
		time.Sleep(sampleInterval)
		samples = append(samples, inUseBytes())
		reqSamples = append(reqSamples, success.Load())
	}

	if len(samples) < 4 {
		t.Fatalf("yalnızca %d örnek toplandı; SOAK_DURATION artırılmalı", len(samples))
	}

	// İlk çeyreğin ve son çeyreğin ortalamalarını karşılaştır.
	q := len(samples) / 4
	if q < 1 {
		q = 1
	}
	avg := func(xs []int64) float64 {
		var sum int64
		for _, x := range xs {
			sum += x
		}
		return float64(sum) / float64(len(xs))
	}

	first := avg(samples[:q])
	last := avg(samples[len(samples)-q:])
	growthPct := (last - first) / first * 100

	peak := samples[0]
	for _, s := range samples {
		if s > peak {
			peak = s
		}
	}

	finalSuccess := success.Load()
	finalBytes := bytesTotal.Load()

	// Her çeyrekte KÜMÜLATİF ARTIŞI (delta) hesapla — kümülatif sayacın
	// kendi ortalamasını karşılaştırmak (önceki yaklaşım) mantıksal olarak
	// boştu: azalmayan bir dizide son çeyrek ortalaması neredeyse her
	// zaman ilk çeyrek ortalamasından büyüktür, trafik bir çeyrek boyunca
	// TAMAMEN dursa bile (ör. ilk dakika yoğun trafik, sonrası ölü tünel
	// — toplam sayaç yüksek kalır ama ikinci çeyrekten sonra hiç artmaz).
	// Asıl önemli miktar, bir PENCERE SIRASINDA kaydedilen artıştır.
	quartileDelta := func(start, end int) int64 {
		from := baseline
		if start > 0 {
			from = reqSamples[start-1]
		}
		return reqSamples[end-1] - from
	}
	quartileDeltas := make([]int64, 4)
	for i := 0; i < 4; i++ {
		start := i * q
		end := start + q
		if i == 3 {
			end = len(reqSamples)
		}
		quartileDeltas[i] = quartileDelta(start, end)
	}

	t.Logf("örnek sayısı=%d ilk=%.1fMB son=%.1fMB tepe=%.1fMB artış=%.1f%% başarılı_istek=%d aktarılan=%.1fMB çeyrek_artışları=%v",
		len(samples), first/(1<<20), last/(1<<20), float64(peak)/(1<<20), growthPct,
		finalSuccess, float64(finalBytes)/(1<<20), quartileDeltas)

	// Trafik canlılık denetimi — GROWTH/PEAK KONTROLLERİNDEN ÖNCE.
	// Tünel ölürse trafik üreticisi sonsuza dek hata alıp 500ms uyur;
	// bellek eğrisi bu durumda da düz kalır ve aşağıdaki denetimler
	// olmadan test yanlışlıkla GEÇTİ raporlar. Süreye göre ölçeklenen bir
	// alt sınır kullanılır ki tek bir süre değerine göre sabitlenmiş bir
	// sayı, farklı SOAK_DURATION değerlerinde anlamsızlaşmasın.
	minSuccess := int64(duration / (10 * time.Second))
	if minSuccess < 1 {
		minSuccess = 1
	}
	if finalSuccess < minSuccess {
		t.Fatalf("yalnızca %d başarılı istek tamamlandı (süre=%s için en az %d bekleniyordu) — "+
			"tünel canlı değil, bellek eğrisi düz görünse bile bu koşu geçersiz",
			finalSuccess, duration, minSuccess)
	}
	// Toplam eşik aşılmış olsa bile, dört çeyreğin HERHANGİ BİRİNDE
	// (yalnızca sonuncusunda değil) sıfır yeni başarılı istek varsa tünel
	// o çeyrekte ölmüş demektir. Bilinçli olarak bir HIZ eşiği DEĞİL:
	// 24 saatlik bir koşuda hız meşru şekilde dalgalanabilir; "sıfır
	// ilerleme" belirsizlik taşımaz, "yavaş ilerleme" taşır.
	for i, d := range quartileDeltas {
		if d == 0 {
			t.Fatalf("çeyrek %d/4'te hiç yeni başarılı istek yok (çeyrek artışları=%v) — "+
				"trafik akışı koşunun bir yerinde durmuş olabilir", i+1, quartileDeltas)
		}
	}

	if growthPct > maxGrowthPct {
		t.Fatalf("bellek %.1f%% büyüdü, üst sınır %.1f%% — sızıntı şüphesi",
			growthPct, maxGrowthPct)
	}
	if peak >= memory.DefaultLimitBytes {
		t.Fatalf("tepe bellek %.1fMB, bütçe %.1fMB",
			float64(peak)/(1<<20), float64(memory.DefaultLimitBytes)/(1<<20))
	}
}
