//go:build linux || android

package wireguard

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

// isOpenFD, verilen dosya tanıtıcısının hâlâ açık olup olmadığını F_GETFD ile
// sınar. Kapalı bir tanıtıcı üzerinde bu çağrı hata döner.
func isOpenFD(fd int) bool {
	_, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
	return err == nil
}

// TestDefaultTUNFactoryDupsFDLeavesOriginalOpen, defaultTUNFactory'nin
// aldığı fd'yi KOPYALADIĞINI ve platformun (Android VpnService'in) orijinal
// tanıtıcısına dokunmadığını kanıtlar. Bir pipe gerçek bir TUN soketi
// olmadığı için CreateUnmonitoredTUNFromFD başarısız olur — bu beklenen ve
// bu testin konusu değil; asıl iddia, başarısızlıktan SONRA bile orijinal
// fd'nin açık kalmasıdır (Kritik bulgu 1: spec Bölüm 4'ün Katman 3'ü, tun
// arayüzü canlı kalırken çekirdeğin yeniden doğmasına dayanır). Bu dosya
// CI'ın gerçekten derlediği tek platform bacağıdır (ubuntu-latest); darwin
// karşılığı tun_darwin_test.go'da olup yalnızca macOS koşucusunda derlenir.
func TestDefaultTUNFactoryDupsFDLeavesOriginalOpen(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe oluşturulamadı: %v", err)
	}
	defer r.Close()
	defer w.Close()

	fd := int(r.Fd())

	dev, err := defaultTUNFactory(fd, 1420)
	if dev != nil {
		dev.Close()
	}
	if err == nil {
		t.Fatal("bir pipe'tan geçerli bir TUN cihazı kurulması beklenmiyordu")
	}

	if !isOpenFD(fd) {
		t.Fatal("defaultTUNFactory başarısız olduktan sonra orijinal fd kapatılmış — kopyalama çalışmıyor")
	}
}

// TestDirectFDWithoutDupWouldCloseOriginal, isOpenFD'nin kopyalama ile
// kopyalamama davranışını gerçekten ayırt edebildiğini kanıtlayan bir kontrol
// testidir: fd'yi KOPYALAMADAN doğrudan os.NewFile'a verip kapatırsak
// (defaultTUNFactory'nin düzeltmeden önceki hatalı davranışının özeti),
// orijinal tanıtıcı da kapanır. Bu test yukarıdaki testin gerçekten bir şey
// kanıtladığını, kör bir "her zaman true" iddiası olmadığını gösterir.
func TestDirectFDWithoutDupWouldCloseOriginal(t *testing.T) {
	r, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("/dev/null açılamadı: %v", err)
	}
	fd := int(r.Fd())

	// os.NewFile, dup YAPMADAN fd'yi doğrudan sarmalar.
	f := os.NewFile(uintptr(fd), "test")
	f.Close()

	if isOpenFD(fd) {
		t.Fatal("kontrol testi: dup'suz sarmalamanın orijinal fd'yi kapatması bekleniyordu; " +
			"isOpenFD testi ayırt edemiyor")
	}
}
