# v0 Kabul Raporu

v1.0'a geçmeden önce bu tablonun tamamı doldurulmuş ve tüm satırlar GEÇTİ olmalıdır.

| Kriter | Kaynak | Hedef | Ölçülen | Sonuç |
|---|---|---|---|---|
| Go birim + entegrasyon testleri | yerel çalıştırma (macOS geliştirme makinesi) | tümü geçer | tüm paketler PASS (`go test ./... -race -count=1`) | GEÇTİ |
| Uçtan uca WireGuard tüneli | Task 10 | trafik akıyor | `TestWireGuardEndToEndCarriesTraffic`, `TestStopClosesTunnelAndZeroesStats` PASS | GEÇTİ |
| tun fd kopyalama regresyonu (darwin/ios) | `tun_darwin_test.go` | orijinal fd açık kalır | PASS (macOS geliştirme makinesi) | GEÇTİ |
| tun fd kopyalama regresyonu (linux/android) | `tun_unix_test.go` | orijinal fd açık kalır | derlenmedi burada (macOS'ta `linux \|\| android` etiketiyle uyuşmuyor); `GOOS=linux` ve `GOOS=android` ile `go vet` temiz — çalıştırma CI'ın Linux bacağında | BEKLEMEDE (CI'da) |
| Soak — bellek artışı (macOS geliştirme makinesi, 5 dk kısa koşu; yalnızca wireguard-go+netstack, HTTP yükü altında — bkz. notlar) | `SOAK_DURATION=5m go test -tags soak ./soak/` | ≤ %15 | %3.7 (başarılı istek=59120, aktarılan≈3695MB — trafik canlılık denetimi dahil düzeltilmiş sürüm) | GEÇTİ |
| Soak — tepe bellek (macOS geliştirme makinesi, 5 dk kısa koşu; yalnızca wireguard-go+netstack, HTTP yükü altında — bkz. notlar) | `SOAK_DURATION=5m go test -tags soak ./soak/` | < 30MB | 16.4MB | GEÇTİ |
| Soak — bellek artışı (Linux, 24s; aynı soak paketi, yalnızca wireguard-go+netstack) | `scripts/soak.sh` | ≤ %15 | | BEKLEMEDE (donanım/süre gerektirir) |
| Soak — tepe bellek (Linux, 24s; aynı soak paketi, yalnızca wireguard-go+netstack) | `scripts/soak.sh` | < 30MB | | BEKLEMEDE (donanım/süre gerektirir) |
| iOS uzantı tepe belleği (gerçek cihaz, 24s) | Xcode Memory Graph | < 32MB | | BEKLEMEDE (**gerçek eksik: donanım değil, kod** — `NETunnelProviderManager` ile tüneli kaydedip başlatacak kod hiç yazılmadı ve konteynerin `DikecVPN.entitlements` dosyasında `com.apple.developer.networking.networkextension` yok; bu olmadan gerçek bir iOS cihazında bu tünel hiçbir şekilde kurulamaz — bkz. notlar) |
| iOS kontrollü yeniden doğuş sayısı (Katman 3 watchdog, 24s) | `statsJSON().restarts` | 0 (bellek baskısı 24s boyunca Katman 3'ü hiç tetiklememeli) | | BEKLEMEDE (aynı eksik önkoşul — bkz. yukarıdaki satır) |
| iOS beklenmedik sonlanma (OOM-kill) sayısı | — hiçbir mekanizma bunu ölçmüyor | 0 | — | KARŞILANMIYOR (v0'da ölçülemez — bkz. notlar) |
| Ağ geçişinde yeniden kurulum | Task 15 Adım 7 | (1) trafik ~5s içinde devam eder<br>(2) `restarts` artmaz<br>(3) `last_handshake_unix_ms` geçişten sonra ilerler<br>(4) dönüşte (hücresel→Wi-Fi) aynı davranış | | BEKLEMEDE (aynı eksik önkoşul — hem Android hem iOS için tünelin gerçek cihazda hiç kurulamadığı satırlara bakın; ayrıca yalnızca (2)'ye bakmak tek başına anlamsızdır — bkz. notlar) |
| Android pil (8s boşta) | `scripts/battery-android.sh` | < %1/saat | | BEKLEMEDE (**gerçek eksik: donanım değil, kod** — `VpnService.prepare()` çağrısı ve kullanıcı onayını isteyecek bir Activity hiç yok; onay alınamadan `establish()` null döner ve tünel hiç kurulamaz. Ayrıca bu makineye `adb` ile bağlı bir cihaz da yok.) |
| Android radyo uyanması | `scripts/battery-android.sh` (`dumpsys batterystats --charged` ayrıştırması) | < 3/saat | | BEKLEMEDE (aynı eksik önkoşul — bkz. yukarıdaki satır. Ayrıca: bu ayrıştırma hiç gerçek cihaz çıktısına karşı denenmedi; gerçekçi ilk beklenti bir GEÇTİ değil, betiğin kapanarak verdiği sahte bir BAŞARISIZ'dır — bkz. notlar.) |
| Android wakelock | kod incelemesi (`WAKE_LOCK` izni istenmiyor, `PowerManager` hiç kullanılmıyor) — `scripts/battery-android.sh` bunu bir kabul kapısı olarak DOĞRULAMAZ, yalnızca `batterystats` çıktısından "wake lock" metnini insanın okuması için ayıklar | uygulamamızdan hiç yok | | BEKLEMEDE (statik güvence burada mevcut; cihaz üzerinde çalışma zamanı doğrulaması için aynı eksik önkoşul geçerli — bkz. notlar) |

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
- iOS Swift kaynak dosyaları (`PacketTunnel` ve `DikecVPN` hedefleri) `xcodebuild
  build -target <T> -sdk iphonesimulator CODE_SIGNING_ALLOWED=NO` ile **derlendi**.
  Bu, kodun sözdizimsel/tip olarak doğru olduğunu gösterir; kodun çalıştığını
  GÖSTERMEZ — bkz. aşağıdaki "Bu makinede doğrulanamadı" bölümündeki ayrı madde.

**Bu makinede doğrulanamadı, gerçek donanım/24 saat gerektirir:**
- 24 saatlik Linux soak koşusu (`scripts/soak.sh` varsayılan `SOAK_DURATION=24h`).
- Gerçek iOS cihazında 24 saatlik Xcode Memory Graph ölçümü (< 32MB tepe) ve
  kontrollü yeniden doğuş sayımı (`statsJSON().restarts`) — ama ikisi de bu makinede
  değil, **gerçek cihazda bile şu an mümkün değil**: `platform/ios` içinde
  `NETunnelProviderManager` ile bir tünel yapılandırması kaydedip başlatan hiçbir
  kod yok, ve konteyner uygulamanın `DikecVPN.entitlements` dosyası
  `com.apple.developer.networking.networkextension` yetkisini taşımıyor (yalnızca
  `PacketTunnel.entitlements` — uzantının kendisi — taşıyor). Bu iki eksik olmadan
  kullanıcı onayı hiç istenemez, uzantı hiç etkinleştirilemez. Sıradaki adım bir
  iPhone temin etmek değil, bu kodu yazmaktır.
- Ağ geçişi (Wi-Fi ↔ hücresel) doğrulaması (Task 15 Adım 7) — yukarıdaki iOS
  eksiğine ek olarak Android tarafında da aynı sınıftan bir eksik var (aşağıya
  bakın), yani bu satır ikisinde birden gerçek cihaza bağlı bir tünel kurulana
  kadar test edilemez. Ayrıca plandaki dört kontrolün yalnızca biri (`restarts`
  artmıyor) rapor tablosunda tutulmuştu; bu, ağ yolundaki hiçbir kodun `restarts`'ı
  artıramaması nedeniyle tek başına anlamsızdı — sayaç dokunulmadığı için gezinme
  çalışsa da çökse de bu kontrol her zaman "geçer". Plandaki diğer üç kontrol
  (trafiğin ~5s içinde devam etmesi, `last_handshake_unix_ms`'nin ilerlemesi, dönüş
  yönünde aynı davranış) tabloya geri eklendi.
- Gerçek Android cihazında 8 saatlik boşta pil ölçümü (`scripts/battery-android.sh`)
  — bu makineye `adb` ile bağlı bir cihaz yok. ANCAK bu, tek engel değil: Android
  tarafında da `VpnService.prepare()` çağıran ve kullanıcı onayı isteyen bir
  Activity hiç yok (yalnızca `DikecVpnService` var). Onay akışı olmadan
  `VpnService.Builder.establish()` her zaman `null` döner ve tünel hiçbir gerçek
  Android cihazında kurulamaz — bu satırın engeli de donanım değil, eksik koddur.
- Android radyo uyanması ve wakelock ölçümleri — yukarıdaki aynı eksik önkoşula
  ek olarak: `scripts/battery-android.sh`, `dumpsys batterystats --charged`
  çıktısındaki "Wakeup alarms:" bölümünü ayrıştırıp saatlik oranı hesaplıyor ve <3
  eşiğine karşı GEÇTİ/BAŞARISIZ döndürüyor; ancak bu ayrıştırma gerçek bir cihaz
  çıktısına karşı hiç test edilmedi (yalnızca elle uydurulmuş örnek metne karşı
  denendi — bkz. task-16-report.md). Android sürümleri arasında metin biçimi
  değişebilir; format uymazsa betik sayıyı bulamaz ve "radyo uyanma sayısı
  çıkarılamadı — elle doğrulanmalı" diyerek BAŞARISIZ döner, sessizce GEÇTİ
  demez. **Beklenti şu şekilde düzeltilmelidir:** `--charged <pkg>` çıktısı yalnızca
  bizim UID'imizin işlemlerini kapsar ve DikecVPN v0 hiçbir alarm kurmuyor; bu
  yüzden ilk gerçek cihaz koşusunda en olası sonuç bir GEÇTİ değil, "Wakeup
  alarms:" bölümünün hiç bulunamamasından kaynaklanan bir **sahte BAŞARISIZ**'dır.
  Bu, betiğin kapalı-başarısız (fail-closed) tasarımının beklenen bir sonucudur;
  ilk çalıştıran kişi bunu bir regresyon sanıp paniklemeden elle doğrulamaya
  geçmelidir. Wakelock tarafında kod zaten temiz (`WAKE_LOCK` izni yok,
  `PowerManager` kullanılmıyor); ancak `scripts/battery-android.sh` bunu hiçbir
  şekilde otomatik doğrulamaz — yalnızca `batterystats` çıktısından "wake lock"
  geçen satırları insanın okuması için yazdırır (`dumpsys power` hiç çalıştırmaz,
  hiçbir eşiğe karşı geçer/kalır kararı vermez). Bu satırın gerçek güvencesi kod
  incelemesidir, betik değil.
- **iOS Swift kodu bu dalda hiç ÇALIŞTIRILMADI.** `xcodebuild build` ile derleme
  doğrulandı (bkz. yukarıdaki madde), ama: bu makinede kurulu bir iOS Simülatör
  çalışma zamanı yok (`xcrun simctl list runtimes` boş döner), `PacketTunnelTests`
  hiçbir zaman gerçekten koşmadı (yalnızca derlendi), ve `.github/workflows/ci.yml`
  içinde hiçbir iOS/macOS-Xcode işi yok — yalnızca `go vet`/`go test` çalıştıran bir
  `macos-latest` bacağı var, bu da yalnızca Go'nun darwin/ios build tag'li
  dosyalarını hedefliyor, Swift'e hiç dokunmuyor. Yani `TunnelNetworkSettingsBuilder`,
  `PacketTunnelProvider` ve bu düzeltme turunda eklenen IPv6-red testleri dahil, bu depodaki
  **hiçbir Swift satırı şu ana kadar tek bir XCTest çalıştırması bile görmedi.**
  iOS bellek tavanı projenin birinci sınıf riski olduğu için bu açıkça
  yazılmalıdır: derlenen kod ile çalıştığı doğrulanmış kod aynı şey değildir.

## Bilinen sınırlamalar (Katman 2)

Spec Bölüm 4'teki üç katmanlı bellek savunmasının Katman 2'si (`ConnLimiter`) v0'da
şeklen mevcut ve birim testleriyle kanıtlanmış olsa da, **üretim paket yolunda hiçbir
çağıranı yok**: `core/tunnel/connlimit.go`'daki `ConnLimiter.Acquire` ve
`core/tunnel/bufpool.go`'daki `tunnel.BufferPool`, testler dışında hiçbir yerden
çağrılmıyor. Bu v0 için doğru bir tasarımdır — WireGuard L3'tür ve paket yolunun
kendisini `wireguard-go`/netstack yönetir, kendi arabellek havuzlarına sahiptir; v0
bir bağlantı-havuzlayan proxy değildir. Ama pratik sonucu şudur: `Watchdog`'un
`OnPauseAccept` çağırdığı an `ConnLimiter.PauseAccept()` gerçekten bir şey durdurmaz
(çünkü hiç kimse `Acquire` çağırmıyor), ve `OnReclaim`'in `ReapIdle()` çağrısı her
zaman sıfır bağlantı reaplar. Üç katmanın yalnızca biri — Katman 1'in
`memory.ReleaseToOS()` çağrısı (`OnReclaim` içinde) — gerçek iş yapıyor. Yukarıdaki
"Go birim + entegrasyon testleri: PASS" satırından "üç katmanlı savunma doğrulandı"
sonucu ÇIKARILMAMALIDIR; doğrulanan yalnızca her katmanın kendi biriminin doğru
çalıştığıdır, üçünün birlikte gerçek trafik altında anlamlı olduğu değil.

Aynı sınırlama soak testine de yansır: `core/soak/soak_test.go`, `wireguard.Adapter`'ı
doğrudan bir netstack TUN ile sürer; `tunnel.Supervisor`, `memory.Watchdog`,
`tunnel.ConnLimiter` ya da `core/dikeccore` paketini HİÇ devreye sokmaz. Yukarıdaki
soak satırlarının PASS'i, "wireguard-go + netstack, HTTP yükü altında bellek
büyümüyor" kanıtıdır — bu doğru ve gerekli ilk kanıttır, ama v0 çekirdeğinin
tamamının (watchdog'un kademeli müdahalesi, kontrollü yeniden doğuş, bağlantı
sınırlayıcı) 24 saat boyunca birlikte ayakta kaldığının kanıtı değildir.

## Notlar

Herhangi bir satır BAŞARISIZ ise: hangi mimari kararın değişmesi gerektiğini yaz,
v1.0 planına geçme.

Şu ana kadar BAŞARISIZ olan satır yok; bir satır (iOS beklenmedik sonlanma sayısı)
v0'ın mevcut araçlarıyla KARŞILANMIYOR olarak işaretlendi (aşağıya bakın). Kısa soak
koşusunun sonucu (%3.7 artış, 16.4MB tepe, gerçek trafik akışı kanıtlanmış olarak)
mimarinin doğru yönde olduğuna işaret ediyor, ancak bu v1.0'a geçiş kararı için
yeterli değil — spec Bölüm 4, 24 saatlik gerçek koşuyu ve gerçek iOS cihazında
Memory Graph ölçümünü şart koşuyor. BEKLEMEDE satırları doldurulmadan bu rapor
"v0 tamamlandı" anlamına gelmez.

**`restarts` sayacının ne ölçüp ne ölçmediği:** `core/tunnel/supervisor.go`'daki
`restarts`, işlem-içi (`atomic.Int64`) ve kalıcı olmayan bir sayaçtır; yalnızca
`Watchdog`'un Katman 3 tetiklediği KONTROLLÜ yeniden doğuşları sayar. iOS uzantısı
sistem tarafından OOM ile öldürülürse bu sayaç, süreçle birlikte yok olur ve bir
sonraki `StatsJSON()` çağrısı yine `restarts: 0` döner — "24 saat boyunca hiç
sorun çıkmadı" ile "gece boyunca 40 kez OOM ile öldürüldü" bu sayaçta AYNI değeri
üretir. Bu yüzden yukarıdaki tabloda bu satır ikiye ayrıldı: "kontrollü yeniden
doğuş sayısı" (bu sayaç neyi gerçekten ölçüyorsa onu) ve ayrı, açıkça KARŞILANMIYOR
işaretli bir "beklenmedik sonlanma (OOM-kill) sayısı" satırı. İkincisini gerçekten
ölçmek için App Group'ta (uzantı süreçler arasında paylaşılan, süreç öldürülse de
hayatta kalan) kalıcı bir sayaç gerekir — bu v0 kapsamında yoktur, v1.0 işidir.

Fix round 1'de düzeltilen bir mimari risk: soak testinin trafik üreticisi,
tünel öldüğünde bile sonsuza dek hata alıp uyuyabiliyordu ve bu durumda bellek
eğrisi düz kalıp test yanlışlıkla GEÇTİ raporlayabiliyordu — kabul kapısının
kendisi sahte yeşil verebiliyordu. Artık başarılı istek sayısı ve aktarılan bayt
sayılıyor, süreye göre ölçeklenen bir asgari eşikle ve ilk/son çeyrek
karşılaştırmasıyla trafiğin gerçekten aktığı doğrulanmadan büyüme/tepe
denetimlerine geçilmiyor.
