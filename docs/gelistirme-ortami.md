# Geliştirme Ortamı Notları

Bu sayfa, yerel makinede derleme/test sırasında karşılaşılan ve depoda başka
hiçbir yerde yazılı olmayan üç tuzağı belgeler. Bir kılavuz değil, bir sayfalık
bir kısayol listesidir.

## Android: JDK sürümü

Sistemin varsayılan JDK'sı (ör. temurin 25) ile `./gradlew` opak bir hatayla
başarısız olabilir (`What went wrong: 25.0.2` gibi). CI, `temurin 17` ile
yeşil çalışıyor; yerel makinede JDK 21 ile de çalıştığı doğrulandı. Sorun,
belirli bir JDK sürümünün eksikliği değil, Gradle'ın sistem varsayılanı olarak
seçtiği sürümün desteklenmemesi.

**Çözüm:** Kendi JDK 21 (ya da CI ile aynı olması için temurin 17) kurulumunuzu
`JAVA_HOME` ile işaret edin, örneğin:

```bash
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"   # macOS
./gradlew :app:testDebugUnitTest
```

`gradle.properties` içine `org.gradle.java.home` **yazmayın** — bu, tek bir
geliştiricinin makinesine özgü mutlak bir yolu depoya gömer ve başka bir
makinede derlemeyi bozar. `JAVA_HOME` ortam değişkeni her geliştiricinin kendi
kurulumuna işaret etmesini sağlar.

## iOS: xcodebuild hedefi

Bu tür makinelerde iOS Simulator platform bileşeni kurulu olmayabilir; bu
durumda `-destination 'generic/platform=iOS Simulator'` başarısız olur ve
yalnızca "Any iOS Device" hedefi görünür. Çalışan biçim, simülatör SDK'sını
doğrudan hedefleyip imzalamayı devre dışı bırakmaktır:

```bash
xcodebuild build -target <HEDEF> -sdk iphonesimulator CODE_SIGNING_ALLOWED=NO
```

Gerçek simülatör çalıştırma/test gerektiren adımlar (Xcode Memory Graph dahil)
için Simulator platform bileşeninin Xcode üzerinden kurulu olduğu bir makine
gerekir; bu, `docs/v0-kabul-raporu.md`'deki donanım gerektiren satırların bir
kısmının bu tür bir makinede de tamamlanamayabileceği anlamına gelir.

## gomobile: gobind önkoşulu

`scripts/build-android.sh` ve `scripts/build-ios.sh`, `gomobile bind`'ı
çağırmadan önce `go install golang.org/x/mobile/cmd/gomobile@latest` ve
`gomobile init` çalıştırır. Bu, `gobind` aracının modül önbelleğinde
bulunmasına bağlıdır; bulunmuyorsa önce şunu çalıştırmak gerekir:

```bash
go get -tool golang.org/x/mobile/cmd/gobind
```

Bu adım depoya otomatik olarak eklenmedi çünkü `go get -tool` gomobile'ın
kendi kurulum akışının bir parçası değil, bu makinede karşılaşılan ve elle
çözülen bir önkoşuldu — burada yalnızca belgeleniyor.
