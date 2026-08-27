# v0 Kabul Raporu

v1.0'a geçmeden önce bu tablonun tamamı doldurulmuş ve tüm satırlar GEÇTİ olmalıdır.

| Kriter | Kaynak | Hedef | Ölçülen | Sonuç |
|---|---|---|---|---|
| Go birim + entegrasyon testleri | yerel çalıştırma (macOS geliştirme makinesi) | tümü geçer | tüm paketler PASS (`go test ./... -race -count=1`) | GEÇTİ |
| Uçtan uca WireGuard tüneli | Task 10 | trafik akıyor | `TestWireGuardEndToEndCarriesTraffic`, `TestStopClosesTunnelAndZeroesStats` PASS | GEÇTİ |
| tun fd kopyalama regresyonu (darwin/ios) | `tun_darwin_test.go` | orijinal fd açık kalır | PASS (macOS geliştirme makinesi) | GEÇTİ |
| tun fd kopyalama regresyonu (linux/android) | `tun_unix_test.go` | orijinal fd açık kalır | derlenmedi burada (macOS'ta `linux \|\| android` etiketiyle uyuşmuyor); `GOOS=linux` ve `GOOS=android` ile `go vet` temiz — çalıştırma CI'ın Linux bacağında | BEKLEMEDE (CI'da) |
| Soak — bellek artışı (macOS geliştirme makinesi, 5 dk kısa koşu) | `SOAK_DURATION=5m go test -tags soak ./soak/` | ≤ %15 | %3.7 (başarılı istek=59120, aktarılan≈3695MB — trafik canlılık denetimi dahil düzeltilmiş sürüm) | GEÇTİ |
| Soak — tepe bellek (macOS geliştirme makinesi, 5 dk kısa koşu) | `SOAK_DURATION=5m go test -tags soak ./soak/` | < 30MB | 16.4MB | GEÇTİ |
| Soak — bellek artışı (Linux, 24s) | `scripts/soak.sh` | ≤ %15 | | BEKLEMEDE (donanım/süre gerektirir) |
| Soak — tepe bellek (Linux, 24s) | `scripts/soak.sh` | < 30MB | | BEKLEMEDE (donanım/süre gerektirir) |
| iOS uzantı tepe belleği (gerçek cihaz, 24s) | Xcode Memory Graph | < 32MB | | BEKLEMEDE (gerçek iOS cihazı gerektirir) |
| iOS beklenmedik yeniden başlatma | `statsJSON().restarts` | 0 | | BEKLEMEDE (gerçek iOS cihazı gerektirir) |
| Ağ geçişinde yeniden kurulum | Task 15 Adım 7 | `restarts` artmıyor | | BEKLEMEDE (gerçek cihazda ağ geçişi simülasyonu gerektirir) |
| Android pil (8s boşta) | `scripts/battery-android.sh` | < %1/saat | | BEKLEMEDE (gerçek Android cihazı gerektirir, `adb` bağlı değil) |
| Android radyo uyanması | `dumpsys batterystats` | < 3/saat | | BEKLEMEDE (gerçek Android cihazı gerektirir; betik sayıyı çıkaramazsa da elle doğrulama gerektirdiğini bildirip BAŞARISIZ döner — bkz. notlar) |
| Android wakelock | `dumpsys power` | uygulamamızdan hiç yok | | BEKLEMEDE (gerçek Android cihazı gerektirir) |

## Bu makinede doğrulanabilenler ile donanım gerektirenler

Bu rapor, macOS geliştirme makinesinde (gerçek iOS/Android cihazı, gerçek Linux CI
koşucusu olmadan) hazırlanmıştır. Aşağıdaki ayrım kasıtlıdır — ölçülmemiş satırları
"GEÇTİ" göstermek yanıltıcı olurdu. Hiçbir satırın "Kaynak"ı, o koşu gerçekte
gerçekleşmemişse "CI" olarak yazılmaz; CI'da henüz koşulmamış her şey ya yerel
makine olarak etiketlenir ya da BEKLEMEDE (CI'da) sayılır.

**Burada doğrulandı:**
- Tüm Go birim/entegrasyon paketleri (`go test ./... -race -count=1`).
- WireGuard uçtan uca tünel testleri (gerçek isimlerle, `-count=1` ile önbellek
  maskelemesi olmadan).
- darwin/ios tun fd kopyalama regresyonu (native derleme ve çalıştırma).
- linux/android tun fd kopyalama regresyonu: yalnızca `go vet` ile çapraz derleme
  doğrulandı (`GOOS=linux` ve `GOOS=android`); bu makine Linux/Android hedefinde test
  koşturamaz, testin gerçek çalıştırılması CI'ın `ubuntu-latest` bacağına kalır.
- Kısa (5 dakikalık) soak koşusu — spec Bölüm 4'ün gerektirdiği sert kapı: PASS,
  %3.7 artış, 16.4MB tepe, 59120 başarılı istek, ≈3695MB aktarım (bkz. yukarıdaki
  tablo satırları). Bu rakamlar, fix round 1'de eklenen trafik canlılık
  denetiminden SONRAKİ koşuya ait — denetim eklenmeden önceki koşu %1.3/16.1MB
  vermişti; iki koşu da eşiklerin içinde ama yeni sayılar gerçek trafik akışının
  kanıtlandığı koşuya ait olduğu için tercih edildi.
- Trafik canlılık denetiminin gerçekten çalıştığı: trafik üreticisi geçici olarak
  erişilemez bir porta yönlendirilip test tekrar koşturuldu; test 0 başarılı
  istekle ve "tünel canlı değil" mesajıyla BAŞARISIZ oldu (bellek eğrisi o koşuda
  da düz görünüyordu — düzeltmeden önce bu durum sessizce GEÇTİ derdi).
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
  `scripts/battery-android.sh`, `dumpsys batterystats --charged` çıktısındaki
  "Wakeup alarms:" bölümünü ayrıştırıp saatlik oranı hesaplıyor ve <3 eşiğine
  karşı GEÇTİ/BAŞARISIZ döndürüyor; ancak bu ayrıştırma gerçek bir cihaz
  çıktısına karşı hiç test edilmedi (yalnızca elle uydurulmuş örnek metne karşı
  denendi — bkz. task-16-report.md). Android sürümleri arasında metin biçimi
  değişebilir; format uymazsa betik sayıyı bulamaz ve "radyo uyanma sayısı
  çıkarılamadı — elle doğrulanmalı" diyerek BAŞARISIZ döner, sessizce GEÇTİ
  demez. Gerçek cihazda ilk çalıştırmada bu ayrıştırmanın doğrulanması gerekir.

## Notlar

Herhangi bir satır BAŞARISIZ ise: hangi mimari kararın değişmesi gerektiğini yaz,
v1.0 planına geçme.

Şu ana kadar BAŞARISIZ olan satır yok. Kısa soak koşusunun sonucu (%3.7 artış,
16.4MB tepe, gerçek trafik akışı kanıtlanmış olarak) mimarinin doğru yönde
olduğuna işaret ediyor, ancak bu v1.0'a geçiş kararı için yeterli değil — spec
Bölüm 4, 24 saatlik gerçek koşuyu ve gerçek iOS cihazında Memory Graph ölçümünü
şart koşuyor. BEKLEMEDE satırları doldurulmadan bu rapor "v0 tamamlandı"
anlamına gelmez.

Fix round 1'de düzeltilen bir mimari risk: soak testinin trafik üreticisi,
tünel öldüğünde bile sonsuza dek hata alıp uyuyabiliyordu ve bu durumda bellek
eğrisi düz kalıp test yanlışlıkla GEÇTİ raporlayabiliyordu — kabul kapısının
kendisi sahte yeşil verebiliyordu. Artık başarılı istek sayısı ve aktarılan bayt
sayılıyor, süreye göre ölçeklenen bir asgari eşikle ve ilk/son çeyrek
karşılaştırmasıyla trafiğin gerçekten aktığı doğrulanmadan büyüme/tepe
denetimlerine geçilmiyor.
