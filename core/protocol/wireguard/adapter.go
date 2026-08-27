package wireguard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"

	"github.com/kaandikec/dikecvpn/core/protocol"
)

// tunDevice, wireguard-go'nun TUN arayüzüne verdiğimiz yerel addır.
// Testlerin netstack tabanlı sahte bir cihaz enjekte etmesini sağlar.
type tunDevice = tun.Device

// ErrNotRunning, çalışmayan bir adaptörde durum sorulduğunda döner.
var ErrNotRunning = errors.New("wireguard: tünel çalışmıyor")

// ErrStartCancelled, bir Start çağrısı tamamlanmadan Stop (ya da başka bir
// Start) tarafından geçersiz kılındığında döner. Çağıran bunu gerçek bir
// kurulum hatasından ayırt edebilir.
var ErrStartCancelled = errors.New("wireguard: başlatma iptal edildi")

func init() {
	protocol.Register("wireguard", func() protocol.Adapter { return New() })
}

// Adapter, WireGuard'ın protocol.Adapter uygulamasıdır.
type Adapter struct {
	mu     sync.Mutex
	dev    *device.Device
	state  protocol.State
	cfg    Config
	logw   io.Writer
	tunFac func(fd, mtu int) (tunDevice, error)

	// gen, her Start çağrısının ait olduğu "kuşaktır". Stop ya da yeni bir
	// Start bunu artırarak devam eden bir Start'ı geçersiz kılar; Start,
	// cihazı yayınlamadan hemen önce kendi kuşağının hâlâ güncel olup
	// olmadığını kontrol eder. Böylece Stop() Start ile yarışıp "durduruldu"
	// derken arka planda tünelin canlı kalması engellenir (spec Bölüm 4).
	gen uint64

	policy KeepalivePolicy
	// screenOn ve lastTrafficUnix atomik okunur; keepalive döngüsü
	// bunlara kilit almadan bakar.
	screenOn        atomic.Bool
	lastTrafficUnix atomic.Int64

	cancelKeepalive context.CancelFunc
}

func New() *Adapter {
	a := &Adapter{
		state:  protocol.StateStopped,
		logw:   io.Discard,
		tunFac: defaultTUNFactory,
		policy: DefaultKeepalivePolicy(),
	}
	a.screenOn.Store(true)
	return a
}

func (a *Adapter) Name() string { return "wireguard" }

// SetLogWriter, wireguard-go loglarının yazılacağı yeri belirler.
// Üretimde bu bir logging.Ring'dir (Task 6).
func (a *Adapter) SetLogWriter(w io.Writer) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if w != nil {
		a.logw = w
	}
}

// SetTUNFactory, TUN oluşturmayı değiştirir. Yalnızca testler çağırır.
func (a *Adapter) SetTUNFactory(f func(fd, mtu int) (tunDevice, error)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tunFac = f
}

// SetScreenState, platform kabuğundan gelen ekran durumunu bildirir.
// Keepalive aralığı bunu okur (spec Bölüm 6).
func (a *Adapter) SetScreenState(on bool) { a.screenOn.Store(on) }

func (a *Adapter) State() protocol.State {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

// Start, yapılandırmayı doğrular, TUN'u kurar ve tüneli ayağa kaldırır.
// Doğrulama TUN'dan ÖNCE yapılır: geçersiz config'de dosya tanıtıcısını
// tüketmek, kabuğun temizlik yapmasını imkânsızlaştırır.
func (a *Adapter) Start(ctx context.Context, pcfg protocol.Config) error {
	cfg, err := Parse(pcfg.Raw)
	if err != nil {
		return err
	}

	a.mu.Lock()
	if a.state != protocol.StateStopped {
		a.mu.Unlock()
		return fmt.Errorf("wireguard: zaten %s durumunda", a.state)
	}
	a.state = protocol.StateStarting
	// Bu Start'ın kuşağını kaydet: bundan sonra araya giren bir Stop ya da
	// başka bir Start gen'i artırır, biz de yayınlama anında bunu fark ederiz.
	a.gen++
	myGen := a.gen
	tunFac := a.tunFac
	logw := a.logw
	a.mu.Unlock()

	mtu := pcfg.MTU
	if mtu <= 0 {
		mtu = cfg.MTU
	}
	if mtu <= 0 {
		mtu = 1420
	}

	tunDev, err := tunFac(pcfg.TunFD, mtu)
	if err != nil {
		a.setStateIfCurrent(myGen, protocol.StateStopped)
		return fmt.Errorf("wireguard: TUN oluşturulamadı: %w", err)
	}

	logger := &device.Logger{
		Verbosef: func(format string, args ...any) {
			fmt.Fprintf(logw, "[wg] "+format+"\n", args...)
		},
		Errorf: func(format string, args ...any) {
			fmt.Fprintf(logw, "[wg][hata] "+format+"\n", args...)
		},
	}

	dev := device.NewDevice(tunDev, conn.NewDefaultBind(), logger)

	uapi, err := cfg.UAPI()
	if err != nil {
		dev.Close()
		a.setStateIfCurrent(myGen, protocol.StateStopped)
		return err
	}
	if err := dev.IpcSet(uapi); err != nil {
		dev.Close()
		a.setStateIfCurrent(myGen, protocol.StateStopped)
		return fmt.Errorf("wireguard: yapılandırma uygulanamadı: %w", err)
	}
	if err := dev.Up(); err != nil {
		dev.Close()
		a.setStateIfCurrent(myGen, protocol.StateStopped)
		return fmt.Errorf("wireguard: cihaz açılamadı: %w", err)
	}

	kctx, cancel := context.WithCancel(context.Background())

	a.mu.Lock()
	if a.gen != myGen {
		// Start tamamlanmadan Stop (ya da başka bir Start) araya girdi.
		// Bu çağrının kurduğu cihazı ASLA yayınlama — sessizce kapat ve
		// iptal edildiğini bildir. Aksi hâlde çağıran "durduruldu" sanırken
		// tünel arka planda canlı kalır (bkz. Kritik bulgu 2).
		a.mu.Unlock()
		cancel()
		dev.Close()
		return ErrStartCancelled
	}
	a.dev = dev
	a.cfg = cfg
	a.state = protocol.StateRunning
	a.cancelKeepalive = cancel
	a.mu.Unlock()

	a.lastTrafficUnix.Store(time.Now().Unix())
	go a.runKeepaliveLoop(kctx)

	return nil
}

func (a *Adapter) setState(s protocol.State) {
	a.mu.Lock()
	a.state = s
	a.mu.Unlock()
}

// setStateIfCurrent, yalnızca çağıranın kuşağı hâlâ güncelse durumu değiştirir.
// Bu sayede geçersiz kılınmış (superseded) bir Start'ın hata yolu, kendisinden
// sonra başlamış yeni bir Start'ın durumunu ezmez.
func (a *Adapter) setStateIfCurrent(gen uint64, s protocol.State) {
	a.mu.Lock()
	if a.gen == gen {
		a.state = s
	}
	a.mu.Unlock()
}

// Stop, tüneli kapatır. İdempotenttir.
func (a *Adapter) Stop() error {
	a.mu.Lock()
	// Kuşağı koşulsuz artır: hâlâ devam eden (henüz a.dev'i yayınlamamış)
	// bir Start varsa onu geçersiz kılar; o Start yayınlama anında bunu
	// görüp kendi kurduğu cihazı sessizce kapatıp temizlenir.
	a.gen++
	dev := a.dev
	cancel := a.cancelKeepalive
	a.dev = nil
	a.cancelKeepalive = nil
	if dev == nil {
		a.state = protocol.StateStopped
		a.mu.Unlock()
		return nil
	}
	a.state = protocol.StateStopping
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	dev.Close()
	a.setState(protocol.StateStopped)
	return nil
}

func (a *Adapter) Stats() protocol.Stats {
	a.mu.Lock()
	dev := a.dev
	a.mu.Unlock()
	if dev == nil {
		return protocol.Stats{}
	}
	ipc, err := dev.IpcGet()
	if err != nil {
		return protocol.Stats{}
	}
	return parseIpcStats(ipc)
}

// Health, aktif yoklama yapmaz; yalnızca mevcut duruma bakar (spec Bölüm 6).
func (a *Adapter) Health() error {
	a.mu.Lock()
	state := a.state
	a.mu.Unlock()
	if state != protocol.StateRunning {
		return ErrNotRunning
	}
	return nil
}

// runKeepaliveLoop, trafik sessizliğini izleyip keepalive aralığını günceller.
// 30 saniyelik tik, aralık kademeleri (2dk / 10dk) için fazlasıyla yeterlidir
// ve kendisi ihmal edilebilir bir uyanma maliyeti taşır.
func (a *Adapter) runKeepaliveLoop(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()

	current := -1
	var lastRx, lastTx int64

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s := a.Stats()
			if s.RxBytes != lastRx || s.TxBytes != lastTx {
				lastRx, lastTx = s.RxBytes, s.TxBytes
				a.lastTrafficUnix.Store(time.Now().Unix())
			}

			idle := time.Since(time.Unix(a.lastTrafficUnix.Load(), 0))
			want := a.policy.Interval(a.screenOn.Load(), idle)
			if want == current {
				continue
			}
			if err := a.applyKeepalive(want); err != nil {
				continue
			}
			current = want
		}
	}
}

// applyKeepalive, tüm karşı taraflar için keepalive aralığını günceller.
// replace_peers KULLANILMAZ — mevcut oturumları düşürmek pahalıdır.
func (a *Adapter) applyKeepalive(sec int) error {
	a.mu.Lock()
	dev := a.dev
	peers := a.cfg.Peers
	a.mu.Unlock()
	if dev == nil {
		return ErrNotRunning
	}

	var b strings.Builder
	for i, p := range peers {
		pubHex, err := decodeKey(fmt.Sprintf("peers[%d].public_key", i), p.PublicKey)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "public_key=%s\n", pubHex)
		fmt.Fprintf(&b, "update_only=true\n")
		fmt.Fprintf(&b, "persistent_keepalive_interval=%d\n", sec)
	}
	return dev.IpcSet(b.String())
}

// parseIpcStats, wireguard-go'nun IpcGet çıktısından sayaçları toplar.
// Birden fazla karşı taraf varsa bayt sayaçları toplanır.
func parseIpcStats(ipc string) protocol.Stats {
	var (
		st        protocol.Stats
		hsSec     int64
		hsNsec    int64
		latestSec int64
		latestNs  int64
	)

	for _, line := range strings.Split(ipc, "\n") {
		key, val, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			continue
		}
		switch key {
		case "tx_bytes":
			st.TxBytes += n
		case "rx_bytes":
			st.RxBytes += n
		case "last_handshake_time_sec":
			hsSec = n
		case "last_handshake_time_nsec":
			hsNsec = n
			// sec/nsec çifti tamamlandı; en yeni el sıkışmayı sakla.
			if hsSec > latestSec || (hsSec == latestSec && hsNsec > latestNs) {
				latestSec, latestNs = hsSec, hsNsec
			}
		}
	}

	if latestSec > 0 {
		st.LastHandshakeUnixMs = latestSec*1000 + latestNs/1_000_000
	}
	return st
}
