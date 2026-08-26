package com.kaandikec.dikecvpn

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.util.Log
import com.kaandikec.dikeccore.Dikeccore

/**
 * Tünelin Android tarafındaki ince kabuğu. Paket işleme yapmaz —
 * yalnızca tun arayüzünü kurar ve dosya tanıtıcısını Go çekirdeğine verir.
 *
 * WAKELOCK ALINMAZ. VpnService zaten korumalı önceliğe sahiptir; wakelock
 * almak saf pil kaybıdır ve Doze uyumunu bozar (spec Bölüm 6).
 */
class DikecVpnService : VpnService() {

    companion object {
        const val ACTION_START = "com.kaandikec.dikecvpn.START"
        const val ACTION_STOP = "com.kaandikec.dikecvpn.STOP"
        const val EXTRA_CONFIG_JSON = "config_json"

        private const val TAG = "DikecVpn"
        private const val CHANNEL_ID = "dikecvpn_tunnel"
        private const val NOTIFICATION_ID = 1
    }

    private var tunInterface: ParcelFileDescriptor? = null
    private var screenReceiver: ScreenStateReceiver? = null
    private var networkMonitor: NetworkMonitor? = null

    // Dikeccore.start() başarıyla tamamlandığında true olur; stopTunnel()'ın
    // Dikeccore.stop()'u yalnızca gerçekten başlamış bir çekirdek için ve
    // yalnızca bir kez çağırmasını sağlar (onRevoke() + onDestroy() ikisi
    // de stopTunnel()'ı tetikleyebilir).
    private var tunnelActive = false

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopTunnel()
                return START_NOT_STICKY
            }
            ACTION_START -> {
                // startForegroundService() ile başlatılan bir servis, sonucu
                // ne olursa olsun kısa sürede startForeground() çağırmak
                // zorundadır; aksi halde Android 12+ üzerinde
                // ForegroundServiceDidNotStartInTimeException oluşur. Bu
                // yüzden başarısızlık ihtimali olan her adımdan ÖNCE çağrılır.
                startForeground(NOTIFICATION_ID, buildNotification())

                val cfg = intent.getStringExtra(EXTRA_CONFIG_JSON)
                if (cfg == null) {
                    Log.e(TAG, "config_json eksik")
                    stopForeground(STOP_FOREGROUND_REMOVE)
                    stopSelf()
                    return START_NOT_STICKY
                }
                startTunnel(cfg)
                // START_STICKY KULLANILMAZ: sistem süreci öldürüp yeniden
                // başlatırsa orijinal intent'i (dolayısıyla config_json'ı)
                // bize geri veremez. config_json WireGuard özel anahtarını
                // taşır; tasarım (spec Bölüm 5) yapılandırmaların Keystore
                // destekli şifreli depoda tutulmasını şart koşar ve v0'da
                // böyle bir depo yoktur. Otomatik yeniden başlamayı kazanmak
                // için özel anahtarı düz depoya yazmak yanlış bir takas
                // olur. Şifreli depolama v1.0'da gelince START_STICKY +
                // config kalıcılığı yeniden ele alınabilir.
                return START_NOT_STICKY
            }
            else -> return START_NOT_STICKY
        }
    }

    private fun startTunnel(configJson: String) {
        val settings = try {
            TunnelSettings.fromJson(configJson)
        } catch (e: IllegalArgumentException) {
            Log.e(TAG, "yapılandırma geçersiz: ${e.message}")
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
            return
        }

        if (settings.dnsServers.isEmpty()) {
            // DNS sızıntısı riski: varsayılan rota tünelden geçse bile DNS
            // sorguları tünel dışındaki sistem çözümleyicisine düşebilir.
            // Tam DNS ele alımı v1.0 işi; burada yalnızca görünür kılıyoruz,
            // reddetmiyoruz.
            Log.w(TAG, "yapılandırmada dns sunucusu yok — DNS sorguları tünel dışına sızabilir")
        }

        val builder = Builder()
            .setSession("DikecVPN")
            .setMtu(settings.mtu)
            .setBlocking(false)

        try {
            settings.addresses.forEach { builder.addAddress(it.address, it.prefixLength) }
            settings.routes.forEach { builder.addRoute(it.address, it.prefixLength) }
            settings.dnsServers.forEach { builder.addDnsServer(it) }
        } catch (e: IllegalArgumentException) {
            // Savunma derinliği: TunnelSettings ayrıştırıcısının kaçırdığı
            // bir şeyi VpnService.Builder kendi doğrulamasıyla yakalayabilir.
            Log.e(TAG, "ağ ayarları VpnService.Builder tarafından reddedildi: ${e.message}")
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
            return
        }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            // Tünel trafiğini "ölçülü" saymayarak sistemin gereksiz
            // kısıtlama uygulamasını önler.
            builder.setMetered(false)
        }

        val fd = try {
            builder.establish()
        } catch (e: Exception) {
            Log.e(TAG, "tun arayüzü kurulamadı", e)
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
            return
        }

        if (fd == null) {
            Log.e(TAG, "establish() null döndü — VPN izni verilmemiş olabilir")
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
            return
        }
        tunInterface = fd

        try {
            // FD'nin sahibi biziz; çekirdek onu kapatmaz. Bu, kontrollü
            // yeniden doğuşun tun arayüzünü koruyabilmesinin sebebidir.
            Dikeccore.start(configJson, fd.fd.toLong())
        } catch (e: Exception) {
            Log.e(TAG, "çekirdek başlatılamadı", e)
            stopTunnel()
            return
        }
        tunnelActive = true

        screenReceiver = ScreenStateReceiver().also { it.register(this) }
        networkMonitor = NetworkMonitor { network ->
            // Tüneli yeniden kurmuyoruz; yalnızca alttaki ağı bildiriyoruz.
            setUnderlyingNetworks(if (network != null) arrayOf(network) else null)
        }.also { it.start(this) }
    }

    private fun stopTunnel() {
        screenReceiver?.unregister(this)
        screenReceiver = null

        networkMonitor?.stop(this)
        networkMonitor = null

        if (tunnelActive) {
            tunnelActive = false
            try {
                Dikeccore.stop()
            } catch (e: Exception) {
                Log.e(TAG, "çekirdek durdurulurken hata", e)
            }
        }

        tunInterface?.close()
        tunInterface = null

        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    override fun onRevoke() {
        // Kullanıcı sistem ayarlarından VPN'i iptal etti.
        stopTunnel()
        super.onRevoke()
    }

    override fun onDestroy() {
        stopTunnel()
        super.onDestroy()
    }

    /**
     * Bildirimde canlı hız göstergesi YOKTUR (spec Bölüm 6): saniyede bir
     * güncelleme, saniyede bir uyanma demektir.
     */
    private fun buildNotification(): Notification {
        val nm = getSystemService(NotificationManager::class.java)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val channel = NotificationChannel(
                CHANNEL_ID,
                "VPN bağlantısı",
                NotificationManager.IMPORTANCE_LOW,
            )
            channel.setShowBadge(false)
            nm.createNotificationChannel(channel)
        }

        return Notification.Builder(this, CHANNEL_ID)
            .setContentTitle("DikecVPN")
            .setContentText("Bağlı")
            .setSmallIcon(android.R.drawable.ic_lock_lock)
            .setOngoing(true)
            .build()
    }
}
