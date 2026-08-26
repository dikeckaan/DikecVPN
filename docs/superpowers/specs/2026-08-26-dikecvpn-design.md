# DikecVPN — Tasarım Dokümanı

**Tarih:** 2026-08-26
**Durum:** Onaylandı, uygulama planı bekliyor
**Kapsam:** Çok protokollü, BYOS (kullanıcı kendi sunucusunu getirir) VPN istemcisi — iOS + Android

---

## 1. Ürün tanımı

DikecVPN bir VPN *servisi* değil, bir VPN *istemcisidir*. Sunucu sağlamayız; kullanıcılar
kendi sunucularını kurar veya bir abonelik linki edinir. Ürünün değeri protokol
genişliğinde, arayüz sadeliğinde ve pil verimliliğindedir.

### Hedef kullanıcı: katmanlı

İki kitleye tek uygulamayla hizmet edilir:

- **Self-hoster / teknik kullanıcı** — kendi VPS'inde Xray veya WireGuard çalıştırır,
  kural yazmak ve log okumak ister.
- **Sansür bölgesindeki son kullanıcı** — sunucusu yoktur, bir abonelik linki veya QR
  alır, tek butonla bağlanmak ister.

Çözüm: varsayılan arayüz basit moddur; *Gelişmiş mod* anahtarı tüm teknik kontrolleri
açar. Gelişmiş mod kapalıyken ilgili ekranlar menüde hiç görünmez — gri, tıklanamaz
öğe bırakılmaz.

---

## 2. Kararlar özeti

| Konu | Karar |
|---|---|
| Teknoloji | Flutter uygulama katmanı + Go protokol çekirdeği + ince native tünel kabukları (~%88 paylaşım) |
| v1.0 protokolleri | Xray ailesi (VLESS/VMess/Trojan/Shadowsocks + Reality/XTLS-Vision), WireGuard, SSH tunnel, proxy köprüsü |
| OpenVPN | v2.0'a ertelendi (ayrı C++ kitaplık, en yüksek pil maliyeti) |
| Dağıtım | Tek uygulama + "Pro" uygulama içi satın alma |
| Ücretsiz katman | Yalnızca WireGuard (her iki platformda), Android'de reklamlı |
| Pro fiyatlandırma | Tek seferlik ömürlük satın alma (ana ürün) + yıllık abonelik seçeneği |
| Reklam | Yalnızca Android — Apple 5.4 maddesi iOS'ta fiilen engelliyor |
| Veri toplama | iOS'ta sıfır; Android'de yalnızca çökme raporu |
| Satın alma doğrulama | Cihaz üstü (StoreKit 2 / Play Billing) — sunucu ve üçüncü taraf servis yok |
| Bellek tavanı | 50MB sistem limitine karşı 32MB kendi bütçemiz |
| Pil eşiği | Boşta bağlı, ekran kapalı: saatlik <%1 tüketim, saatte <3 radyo uyanması |

---

## 3. Mimari

```
┌─────────────────────────────────────────────┐
│  Flutter uygulama katmanı (Dart)            │  UI, config yönetimi,
│  — Pigeon ile tip-güvenli köprü —           │  IAP, reklam, yetki matrisi
├──────────────────┬──────────────────────────┤
│ iOS: Swift       │ Android: Kotlin          │  ~500 satır × 2
│ PacketTunnel     │ VpnService               │  tünel kabuğu
│ Provider         │                          │
├──────────────────┴──────────────────────────┤
│  dikec-core (Go) — xcframework / AAR        │  Xray, WireGuard, SSH,
│  Xray-core · wireguard-go · ssh · tun2socks │  proxy köprüsü
└─────────────────────────────────────────────┘
```

**"Tek codebase" gerçekliği.** iOS'ta tünel zorunlu olarak bir Network Extension
target'ında, Android'de `VpnService` içinde çalışır; bu kabuklar paylaşılamaz.
Gerçekçi hedef ~%88 paylaşım, ~%12 platform-native kabuk.

**Süreç ayrımı.** Uygulama katmanı ile tünel ayrı süreçlerde yaşar. Flutter tarafı
çökse bile tünel çalışmaya devam eder. Aralarındaki tek bağ durum okumaya yarayan bir
IPC kanalıdır (iOS'ta App Group + `NEVPNConnection`, Android'de bound service). IPC
koparsa arayüz "durum bilinmiyor" gösterir; tünel etkilenmez.

**Neden bu yaklaşım.** Kotlin Multiplatform + Compose alternatifi Android tarafında
köprü tekliği kazandırırdı, ancak Compose'un iOS olgunluğu (kaydırma fiziği, metin
seçimi, erişilebilirlik) "kurumsal kalite arayüz" hedefi için doğrudan risk. Tamamen
native iki UI ise "tek codebase" isteğine aykırı.

---

## 4. Bellek dayanıklılığı

iOS Network Extension süreçlerinin yaklaşık 50MB bellek tavanı vardır; aşıldığında
sistem uzantıyı öldürür ve kullanıcı bunu "VPN kendiliğinden düştü" olarak yaşar.
Bu, projenin birinci sınıf riskidir. Üç katmanlı savunma:

### Katman 1 — Bütçe (bellek hiç şişmez)

- Hedef tavan **32MB**; 18MB marj kasıtlı.
- Go tarafında `debug.SetMemoryLimit(30MB)` + `SetGCPercent(20)`.
- Paket buffer'ları `sync.Pool` üzerinden sabit boyutlu ve önceden tahsisli;
  paket başına allocation yok.
- **gVisor userspace TCP/IP yığını iOS'ta kapalı** — bağlantı başına segment kuyruğu
  tutar, asıl bellek tüketen odur. Yerine doğrudan L3 paket yolu.
- Xray derleme etiketleriyle budanır: kullanılmayan transportlar ve DNS sunucu modülü
  binary'ye hiç girmez.
- Eşzamanlı bağlantı tavanı (varsayılan 512) + 90 saniyelik idle bağlantı toplayıcısı.
  (Tek bir tarayıcı sekmesi 100+ soket açabilir; sınırsız bırakmak OOM’un en kısa
  yoludur.)
- Loglar sabit boyutlu ring buffer'da; diske yazmak opsiyonel.

### Katman 2 — Watchdog (şişerse önce temizlik)

Uzantı içindeki gözlemci, iOS'un `os_proc_available_memory()` API'siyle kalan belleği
ölçer. Kademeli müdahale:

1. **Kalan bellek < 12MB:** `FreeOSMemory` + idle bağlantıları kesme + DNS önbelleğini
   boşaltma
2. **Kalan bellek < 8MB:** yeni bağlantı kabulünü geçici durdurma
3. **Kalan bellek < 6MB:** Katman 3 devreye girer

### Katman 3 — Kontrollü yeniden doğuş

Sistem uzantıyı öldürmeden önce çekirdeği biz yeniden kurarız: mevcut soketler düşer,
tünel arayüzü ayakta kalır, kullanıcı 1–2 saniyelik takılma görür ama "bağlantı
kesildi" bildirimi almaz. Sistem yine de öldürürse `NEOnDemandRule` tüneli otomatik
geri getirir. Beklenmedik yeniden başlatmalar cihazda sayılır (dışarı gönderilmez —
App Store 5.4 gereği), böylece hangi protokolün sızdırdığı sahada görülebilir.

### Doğrulama

v0'ın çıktısı bir özellik değil, bir testtir: gerçek cihazda 24 saat sürekli trafik
altında iOS uzantısının bellek eğrisi. Eğri düz değilse mimari değişir; üstüne özellik
yazılmaz.

---

## 5. Protokol çekirdeği ve config modeli

### Adaptör arayüzü

Her protokol tek bir Go arayüzünü uygular: `Start(cfg) / Stop() / Stats() / Health()`.
Üst katmanlar hangi protokolün çalıştığını bilmez. OpenVPN v2.0'da C++ tarafını bu
aynı arayüzün arkasına saklayarak girer — arayüz katmanına dokunulmaz.

### v1.0 kapsamı

| Aile | İçerik |
|---|---|
| Xray | VLESS, VMess, Trojan, Shadowsocks |
| Güvenlik katmanı | Reality, XTLS-Vision |
| Taşıma | TCP, WebSocket, gRPC, HTTPUpgrade, XHTTP |
| WireGuard | Saf userspace |
| SSH tunnel | SSH üzerinden SOCKS5 kurup tünele bağlar |
| Proxy köprüsü | Herhangi bir HTTP/SOCKS proxy'sini sistem geneli VPN'e çevirir |

### Config girişi — beş yol, tek model

1. URI yapıştırma (`vless://`, `vmess://`, `trojan://`, `ss://`, `ssh://`)
2. Abonelik linki (base64 liste, Clash YAML, sing-box JSON, v2rayN formatı)
3. QR tarama
4. Dosya içe aktarma (`.conf`, `.json`)
5. Manuel form

Panoya bir config kopyalanıp uygulama açıldığında otomatik algılanır ve içe aktarma
önerilir — sansür bölgesindeki kullanıcının en sık kullandığı akış budur.

Hepsi tek bir iç modele normalize edilir: **Profil Grubu → Uç Nokta**. Arayüz, kural
motoru ve istatistikler yalnızca bu modeli görür.

### Sorumluluk sınırı: Dart parse eder, Go çalıştırır

Dart tarafı "kullanıcı ne verdi"yi anlamaktan sorumludur (URI'ler, abonelik formatları,
insan-okunur hata mesajları). Go tarafı normalize modeli alıp kendi çalışma zamanı
yapılandırmasına çevirir. Yeni bir abonelik formatı çekirdeğe dokunmadan eklenir; yeni
bir protokol parse katmanına dokunmadan eklenir.

### Saklama

Config'ler özel anahtar ve parola içerir. iOS'ta Keychain, Android'de Keystore destekli
şifreli depo. Düz dosyada tutulmaz, loglara asla yazılmaz, iCloud/Google yedeklemesinden
hariç tutulur.

### Kural motoru (routing)

Alan adı, IP/CIDR ve GeoIP bazlı; yerel siteler tünelden çıkmadan doğrudan gider — hem
hız hem pil kazancı.

**Platform asimetrisi:** Uygulama bazlı ayrıştırma (split tunneling) Android'de
`VpnService` ile mümkündür. **iOS'ta Apple bunu kurumsal MDM dışında hiçbir uygulamaya
vermez.** iOS'ta bu bölüm arayüzde hiç görünmez.

### Teşhis

Gecikme testi ICMP ping değil, gerçek protokol el sıkışması üzerinden ölçülür (ICMP çoğu
sunucuda kapalıdır ve sansür ortamında yanıltıcıdır). Hata durumunda "bağlanamadı"
değil, hangi aşamada kalındığı bildirilir: DNS / TCP / TLS / kimlik doğrulama.

---

## 6. Pil optimizasyonu

Pil tüketimini UI framework'ü belirlemez. VPN bağlıyken arayüz kapalıdır; şarj tünel
sürecinde — paket işleme döngüsünde, kripto çağrılarında ve radyoyu uyandıran
keepalive'larda — yanar.

### 1. Radyo uyandırma (baskın etken)

Hücresel modem veri gönderdikten sonra saniyelerce yüksek güç durumunda kalır ("tail
energy"). Her 25 saniyede bir gönderilen 32 baytlık keepalive, megabaytlarca indirmeden
daha çok pil yakabilir. WireGuard'ın varsayılan `PersistentKeepalive=25` ayarı tam
olarak bu tuzaktır.

**Adaptif keepalive:** ekran açıkken veya son bir dakikada trafik varken 25 saniye; ekran
kapalı ve 2 dakikadır trafik yokken 60 saniye; 10 dakikadır trafik yokken 180 saniye. İlk
pakette normal aralığa döner; NAT eşlemesi bu arada düşmüşse yeniden el sıkışılır —
maliyeti bir kerelik gecikme, kazancı gecelik onlarca uyanmanın
ortadan kalkması.

**Pasif sağlık tespiti:** Xray sağlık kontrolü ping'leri için aktif yoklama yok. Trafik
akıyorsa bağlantının sağlıklı olduğu zaten bellidir.

### 2. Paket döngüsündeki CPU

- Toplu okuma/yazma; syscall sayısını düşürmek doğrudan pil tasarrufudur.
- WireGuard tarafında segmentasyon offload açık.
- Busy-poll hiçbir yerde yok; tüm okumalar bloklamalı.
- Şifre seçimi CPU yeteneğine göre: ARM donanım AES hızlandırması varsa AES-GCM, yoksa
  ChaCha20-Poly1305.

### 3. Kendi yarattığımız uyanmalar

- Android kalıcı bildirimindeki canlı hız göstergesi **varsayılan kapalı** (saniyede bir
  UI güncellemesi demektir).
- Uygulama ön planda değilken istatistik yayını tamamen durur.
- **Wakelock hiçbir koşulda alınmaz.** `VpnService` zaten korumalı önceliğe sahiptir;
  wakelock almak saf pil kaybıdır ve Doze uyumunu bozar.
- Abonelik güncellemesi fırsatçıdır: varsayılan olarak yalnızca Wi-Fi'da ve tercihen
  şarjdayken.

### 4. Ağ geçişleri

Wi-Fi ↔ hücresel geçişinde tünel sıfırdan kurulmaz; alttaki ağ yolu izlenip bağlantı
taşınır (WireGuard bunu doğal destekler, Xray tarafında oturum yeniden kullanılır).

### Kabul kriteri

Android'de `batterystats` ile uyanma sayısı, iOS'ta MetricKit ile CPU ve hücresel süre
ölçülür. Eşik: **bağlı ama boşta, ekran kapalı, 8 saat → saatlik tüketim %1'in altında
ve saatte 3'ten az radyo uyanması.** Bu eşiği geçmeyen sürüm yayınlanmaz.

---

## 7. Arayüz ve tasarım dili

### Bilgi mimarisi

Üç sekme: **Bağlan**, **Profiller**, **Ayarlar**. Fazlası yok.

**Ana ekran** tek bir işi yapar: durumu okunur kılmak ve bağlamak. Ortada büyük ve net
durum göstergesi, altında aktif profil adı ve protokol rozeti, altında tek büyük eylem
butonu. İkincil bilgi: bağlantı süresi ve oturum toplam trafiği.

**Canlı hız göstergesi yok** — hem pil maliyeti (saniyede bir uyanma) hem de kurumsal
ciddiyetle uyuşmayan "gösterge paneli" estetiği. İsteyen gelişmiş modda açar.

### Kurumsal kalite — somut karşılığı

- Nötr gri-mavi palet, tek vurgu rengi. Durum renkleri yalnızca durum bildirir,
  dekorasyon yapmaz.
- Tipografide üç seviyelik sıkı hiyerarşi. 4pt boşluk ızgarası. Tek ikon seti.
- Animasyonlar 200ms'lik durum geçişleriyle sınırlı. Nabız atan halkalar, kayan
  gradyanlar, kutlama efektleri yok.
- Karanlık mod birinci sınıf: renk kararları en baştan iki tema için token olarak
  tanımlanır.
- Görsel dil iki platformda aynı (ne Material ne Cupertino taklidi); **davranışlar
  yereldir** — geri hareketi, kaydırma fiziği, haptikler platform kurallarına uyar.

### İlk açılış akışı

Tek soru: sunucun var mı?
- **Varsa** üç yol: yapıştır, QR tara, abonelik linki.
- **Yoksa:** uygulamanın sunucu sağlamadığı açıkça söylenir, uygulama içi kurulum
  rehberine yönlendirilir.

**iOS ücretsiz kullanıcı ekranı (zorunlu):** ücretsiz sürümde yalnızca WireGuard'ın
kullanılabildiği ve kısıtlı ağlarda WireGuard'ın engellenebileceği, mağaza açıklamasında
*ve* ilk açılışta açıkça yazılır. Bu, "bağlanmıyor" yorumlarına karşı tek gerçek
savunmadır.

### Erişilebilirlik ve yerelleştirme

Dinamik yazı boyutu, ekran okuyucu etiketleri, AA kontrast eşiği. Diller: Türkçe,
İngilizce, Farsça, Rusça, Arapça, Çince. Farsça ve Arapça için sağdan sola yerleşim
baştan hesaba katılır.

---

## 8. Monetizasyon ve yetki matrisi

### Tek kural seti

Uygulama içinde tek bir *yetki* nesnesi: kademe (ücretsiz/Pro), kaynak (satın
alma/promosyon), varsa bitiş tarihi. Tüm özellik kapıları yalnızca bu nesneye bakar.
Platform farkı tek bir yerde toplanır: reklam gösterilip gösterilmeyeceği.

| | Ücretsiz | Pro |
|---|---|---|
| WireGuard | ✓ | ✓ |
| VLESS / VMess / Trojan / Shadowsocks / Reality | — | ✓ |
| SSH tunnel, proxy köprüsü | — | ✓ |
| Profil sayısı | sınırsız | sınırsız |
| Gelişmiş mod (kural editörü, loglar, teşhis) | ✓ | ✓ |
| Reklam (yalnızca Android) | var | yok |

Profil sayısı ve gelişmiş mod bilerek ücretsiz bırakıldı: teknik kullanıcıyı ilk gün
kaybetmemek ve ödeme duvarını tek anlaşılır çizgide tutmak için — "çalışan protokol
Pro'da". İkinci bir kısıt dönüşümü artırmaz, yalnızca uygulamayı cimri gösterir.

### Fiyatlandırma

Ana ürün tek seferlik ömürlük satın alma; yanında daha ucuz yıllık abonelik seçeneği.
İran, Rusya ve Türkiye için ayrı düşük fiyat kademesi.

### Satın alma doğrulaması — sunucusuz

Makbuzlar cihaz üzerinde doğrulanır (StoreKit 2'nin imzalı işlem kaydı, Play Billing'in
yerel imza doğrulaması). **Üçüncü taraf abonelik servisi kullanılmaz** — hem altyapı
bağımlılığı yaratır hem kullanıcı verisini üçüncü tarafa göndermek Apple 5.4 ile gri
alana girer. Bedeli köklendirilmiş cihazlarda kırılabilirlik; bu kategoride kabul
edilebilir.

### Reklam yerleşimi (yalnızca Android)

- Ana ekranda banner **yok** — durum ekranının temizliği ürünün kimliğidir.
- Geçiş reklamı yalnızca bağlantı *kesildikten sonra*; bağlanırken asla (kullanıcının
  acelesi vardır, oraya reklam koymak kaldırma sebebidir).
- Asıl kaldıraç **ödüllü reklam**: "izle, 24 saat tüm protokolleri dene". Ücretsiz
  kullanıcının Reality'yi kendi ağında test etmesini sağlar — dönüşüm hunisinin kalbi.
- Reklam katmanı bir arayüzün arkasındadır; **iOS derlemesine AdMob SDK'sı hiç girmez**
  (bağımlılık koşullu, boş uygulama).
- Reklam SDK'sı tünel sürecine asla yüklenmez, yalnızca arayüz sürecinde yaşar.

### Veri toplama: sıfır

iOS'ta analitik yok, Android'de yalnızca çökme raporu. Bu bir kısıt değil,
konumlandırmadır: "hiçbir veri toplamıyoruz" VPN kategorisinde en güçlü satış argümanı
ve 5.4 uyumluluğunun garantisidir.

---

## 9. Mağaza uyumluluğu ve riskler

### App Store (iOS)

Kılavuz 5.4: *"Apps offering VPN services must utilize the NEVPNManager API and may only
be offered by developers enrolled as an organization."*

| Kapı | Durum |
|---|---|
| **Kuruluş hesabı zorunlu** | Şahıs hesabıyla kesin red. D-U-N-S numaralı tüzel kişilik gerekir. Hazırlığı haftalar sürer — **ilk günden başlatılmalı.** |
| **Reklam 5.4 ile çakışıyor** | *"VPN apps may not sell, use, or disclose to third parties any data for any purpose."* Reklam SDK'ları tanımı gereği cihaz verisini üçüncü tarafa gönderir. Çözüm: iOS'ta reklam yok. |
| **Reviewer test edemezse red** | BYOS'un pratik tuzağı. App Review Notes'a **çalışan bir test sunucusu config'i** konur; bu sunucu review süresince ayakta tutulur. |
| Metadata dili | "sansür aşma / bypass / unblock" değil; "network utility, proxy client, secure tunnel". |
| Bölgesel | Lisans zorunlu ülkelerde (Rusya, Çin, BAE, Umman) storefront'tan çıkarılır. Çin App Store'da bu kategori kapalıdır. |
| 4.2 minimum fonksiyonellik | Katmanlı arayüz ve gelişmiş mod bu riski zaten karşılar. |

### Google Play (Android)

`VpnService` için Play Console'da VPN beyan formu doldurulur. Reklam serbest, kuruluş
hesabı zorunluluğu yok. iOS'a kıyasla belirgin şekilde kolay.

### Diğer açık riskler

- **iOS bellek tavanı** — projenin birinci sınıf riski; Bölüm 4'teki üç katmanlı savunma
  ve v0 soak testi bunun içindir.
- **iOS ücretsiz katman algısı** — WireGuard sansür ortamında bloklanır; ücretsiz
  kullanıcılar "bağlanmıyor" diye düşük puan verebilir. Karşı önlem: mağaza açıklaması
  ve ilk açılışta açık uyarı (Bölüm 7).
- **Upstream takibi** — Xray-core hızlı gelişir; çekirdek bağımlılığı sabit sürüme
  pinlenir, yükseltmeler entegrasyon testleriyle kapıdan geçirilir.

---

## 10. Modül sınırları ve test stratejisi

### Repo yapısı

```
core/       Go — protocol/{xray,wireguard,ssh,proxybridge},
            tunnel/ (paket yolu, buffer havuzu), memory/ (watchdog), stats/
platform/   ios/ (PacketTunnelProvider, Swift) · android/ (VpnService, Kotlin)
app/        Flutter — domain/ data/ bridge/ features/ design/
bridge/     Pigeon şemaları — Dart↔native sözleşmesinin tek doğruluk kaynağı
```

### Test stratejisi — dördü de zorunlu

**Entegrasyon (asıl değer burada).** CI'da Docker ile gerçek Xray, WireGuard ve SSH
sunucuları ayağa kalkar; çekirdek bunlara uçtan uca bağlanıp trafik geçirir. Protokol
istemcisinde birim testler yanıltıcıdır — gerçek sunucuyla konuşmayan test bir şey
kanıtlamaz.

**Bellek.** Yük altında heap profili her PR'da; 24 saatlik soak testi gecelik.
**Kritik tuzak: iOS simülatöründe uzantı bellek limiti uygulanmaz.** Bu testler gerçek
cihazda koşmak zorundadır.

**Parser corpus'u.** Sahada karşılaşılan her bozuk veya sıra dışı config, test
corpus'una kalıcı vaka olarak eklenir. Zamanla projenin en değerli varlığı olur.

**Yetki matrisi.** Ödeme kapıları ayrı ve tam kapsamlı test edilir — buradaki hata ya
geliri sızdırır ya ödeyen kullanıcıyı kilitler.

**Pil.** Gecelik cihaz testi, Bölüm 6 eşiklerine karşı otomatik kontrol; eşik aşılırsa
derleme kırmızıya döner.

---

## 11. Sürüm planı

| Sürüm | Kapsam |
|---|---|
| **v0** (iç sürüm, mağazaya çıkmaz) | Çekirdek iskeleti, WireGuard, iki tünel kabuğu, bellek savunmasının üç katmanı, soak ve pil ölçüm hattı. Çıktısı: arayüzsüz ama 24 saat ayakta kalan tünel. Projenin can alıcı riski burada kapanır. |
| **v1.0** (ilk mağaza sürümü) | Xray ailesi, SSH tunnel, proxy köprüsü, config içe aktarmanın beş yolu, arayüz, yetki matrisi, satın alma, Android reklamları, temel kural motoru. |
| **v1.1** | Gelişmiş modun derinleşmesi, ek diller, saha geri bildirimleri. |
| **v2.0** | OpenVPN. |

Her sürüm kendi uygulama planını alır. Bu doküman tüm sistemin mimari referansıdır;
**çıkarılacak ilk uygulama planı yalnızca v0'ı kapsar** — çünkü v0'ın sonucu (bellek
eğrisi düz mü) v1.0'ın nasıl yazılacağını değiştirebilir.

### Paralel yürüyen hazırlık işleri (kod değil)

Bunlar v0 ile aynı gün başlar, çünkü teslim süreleri uzundur:

- Apple Developer **kuruluş** hesabı + D-U-N-S başvurusu
- Google Play geliştirici hesabı + VPN beyan formu
- Gizlilik politikası metni ve barındırması
- App Review için kalıcı test sunucusu (Xray + WireGuard)
