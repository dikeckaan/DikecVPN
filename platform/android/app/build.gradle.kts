plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "com.kaandikec.dikecvpn"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.kaandikec.dikecvpn"
        // minSdk 26 (Oreo): Notification.Builder(Context, String) (kanallı
        // bildirim kurucusu) API 26'dan önce yoktur ve DikecVpnService bunu
        // koşulsuz çağırır. foregroundServiceType="specialUse" de zaten
        // modern Android varsayıyor; AndroidX'i yalnızca NotificationCompat
        // için eklemek bu v0 kabuğu için gereksiz ağırlık olurdu.
        minSdk = 26
        targetSdk = 35
        versionCode = 1
        versionName = "0.1"
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    kotlinOptions {
        jvmTarget = "17"
    }

    // v0 kabuğu: UI yok, kaynak (resources) yok — spec YAGNI.
    sourceSets {
        getByName("main") {
            res.setSrcDirs(emptyList<String>())
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
        }
    }
}

dependencies {
    // Task 12'nin ürettiği gomobile AAR'ı (build-android.sh ile üretilir).
    implementation(files("libs/dikeccore.aar"))

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.mockito:mockito-core:5.14.2")
    // android.jar'daki org.json.* sınıfları JVM birim testlerinde "Stub!"
    // fırlatır; gerçek JVM uygulamasını test classpath'inde önce koyarak
    // TunnelSettings'in JSONObject kullanımını test edilebilir kılar.
    testImplementation("org.json:json:20240303")
}
