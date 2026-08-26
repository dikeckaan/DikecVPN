# v0 Kabul Raporu

v1.0'a geçmeden önce bu tablonun tamamı doldurulmuş ve tüm satırlar GEÇTİ olmalıdır.

| Kriter | Kaynak | Hedef | Ölçülen | Sonuç |
|---|---|---|---|---|
| Go birim + entegrasyon testleri | CI | tümü geçer | tüm paketler PASS (`go test ./... -race -count=1`, macOS geliştirme makinesi) | GEÇTİ |
| Uçtan uca WireGuard tüneli | Task 10 | trafik akıyor | `TestWireGuardEndToEndCarriesTraffic`, `TestStopClosesTunnelAndZeroesStats` PASS | GEÇTİ |
| tun fd kopyalama regresyonu (darwin/ios) | `tun_darwin_test.go` | orijinal fd açık kalır | PASS (macOS geliştirme makinesi) | GEÇTİ |
| tun fd kopyalama regresyonu (linux/android) | `tun_unix_test.go` | orijinal fd açık kalır | derlenmedi burada (macOS'ta `linux \|\| android` etiketiyle uyuşmuyor); `GOOS=linux` ve `GOOS=android` ile `go vet` temiz — çalıştırma CI'ın Linux bacağında | BEKLEMEDE (CI'da) |
| Soak — bellek artışı (Linux, 5 dk kısa koşu) | `SOAK_DURATION=5m go test -tags soak ./soak/` | ≤ %15 | %1.3 | GEÇTİ |
| Soak — tepe bellek (Linux, 5 dk kısa koşu) | `SOAK_DURATION=5m go test -tags soak ./soak/` | < 30MB | 16.1MB | GEÇTİ |
| Soak — bellek artışı (Linux, 24s) | `scripts/soak.sh` | ≤ %15 | | BEKLEMEDE (donanım/süre gerektirir) |
| Soak — tepe bellek (Linux, 24s) | `scripts/soak.sh` | < 30MB | | BEKLEMEDE (donanım/süre gerektirir) |
| iOS uzantı tepe belleği (gerçek cihaz, 24s) | Xcode Memory Graph | < 32MB | | BEKLEMEDE (gerçek iOS cihazı gerektirir) |
| iOS beklenmedik yeniden başlatma | `statsJSON().restarts` | 0 | | BEKLEMEDE (gerçek iOS cihazı gerektirir) |
| Ağ geçişinde yeniden kurulum | Task 15 Adım 7 | `restarts` artmıyor | | BEKLEMEDE (gerçek cihazda ağ geçişi simülasyonu gerektirir) |
| Android pil (8s boşta) | `scripts/battery-android.sh` | < %1/saat | | BEKLEMEDE (gerçek Android cihazı gerektirir, `adb` bağlı değil) |
| Android radyo uyanması | `dumpsys batterystats` | < 3/saat | | BEKLEMEDE (gerçek Android cihazı gerektirir) |
| Android wakelock | `dumpsys power` | uygulamamızdan hiç yok | | BEKLEMEDE (gerçek Android cihazı gerektirir) |

## Bu makinede doğrulanabilenler ile donanım gerektirenler

Bu rapor, macOS geliştirme makinesinde (gerçek iOS/Android cihazı, gerçek Linux CI
koşucusu olmadan) hazırlanmıştır. Aşağıdaki ayrım kasıtlıdır — ölçülmemiş satırları
"GEÇTİ" göstermek yanıltıcı olurdu:

**Burada doğrulandı:**
- Tüm Go birim/entegrasyon paketleri (`go test ./... -race -count=1`).
- WireGuard uçtan uca tünel testleri (gerçek isimlerle, `-count=1` ile önbellek
  maskelemesi olmadan).
- darwin/ios tun fd kopyalama regresyonu (native derleme ve çalıştırma).
- linux/android tun fd kopyalama regresyonu: yalnızca `go vet` ile çapraz derleme
  doğrulandı (`GOOS=linux` ve `GOOS=android`); bu makine Linux/Android hedefinde test
  koşturamaz, testin gerçek çalıştırılması CI'ın `ubuntu-latest` bacağına kalır.
- Kısa (5 dakikalık) soak koşusu — spec Bölüm 4'ün gerektirdiği sert kapı: PASS,
  %1.3 artış, 16.1MB tepe (bkz. yukarıdaki tablo satırları).
- `scripts/soak.sh` ve `scripts/battery-android.sh` için `bash -n` sözdizimi
  denetimi ve `.github/workflows/ci.yml` için YAML ayrıştırma denetimi.

**Bu makinede doğrulanamadı, gerçek donanım/24 saat gerektirir:**
- 24 saatlik Linux soak koşusu (`scripts/soak.sh` varsayılan `SOAK_DURATION=24h`).
- Gerçek iOS cihazında 24 saatlik Xcode Memory Graph ölçümü (< 32MB tepe) ve
  beklenmedik yeniden başlatma sayımı (`statsJSON().restarts == 0`).
- Ağ geçişi (Wi-Fi ↔ hücresel) sırasında `restarts` sayacının artmadığının gerçek
  cihazda doğrulanması (Task 15 Adım 7 prosedürü).
- Gerçek Android cihazında 8 saatlik boşta pil ölçümü (`scripts/battery-android.sh`)
  — bu makineye `adb` ile bağlı bir cihaz yok.
- Android radyo uyanması ve wakelock ölçümleri — aynı nedenle donanım gerektirir.

## Notlar

Herhangi bir satır BAŞARISIZ ise: hangi mimari kararın değişmesi gerektiğini yaz,
v1.0 planına geçme.

Şu ana kadar BAŞARISIZ olan satır yok. Kısa soak koşusunun sonucu (%1.3 artış,
16.1MB tepe) mimarinin doğru yönde olduğuna işaret ediyor, ancak bu v1.0'a geçiş
kararı için yeterli değil — spec Bölüm 4, 24 saatlik gerçek koşuyu ve gerçek iOS
cihazında Memory Graph ölçümünü şart koşuyor. BEKLEMEDE satırları doldurulmadan
bu rapor "v0 tamamlandı" anlamına gelmez.
