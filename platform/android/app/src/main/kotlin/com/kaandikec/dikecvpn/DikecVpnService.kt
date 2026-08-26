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

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopTunnel()
                return START_NOT_STICKY
            }
            ACTION_START -> {
                val cfg = intent.getStringExtra(EXTRA_CONFIG_JSON)
                if (cfg == null) {
                    Log.e(TAG, "config_json eksik")
                    stopSelf()
                    return START_NOT_STICKY
                }
                startTunnel(cfg)
                // START_STICKY: sistem süreci öldürürse yeniden başlatsın.
                return START_STICKY
            }
            else -> return START_NOT_STICKY
        }
    }

    private fun startTunnel(configJson: String) {
        val settings = try {
            TunnelSettings.fromJson(configJson)
        } catch (e: IllegalArgumentException) {
            Log.e(TAG, "yapılandırma geçersiz: ${e.message}")
            stopSelf()
            return
        }

        val builder = Builder()
            .setSession("DikecVPN")
            .setMtu(settings.mtu)
            .setBlocking(false)

        settings.addresses.forEach { builder.addAddress(it.address, it.prefixLength) }
        settings.routes.forEach { builder.addRoute(it.address, it.prefixLength) }
        settings.dnsServers.forEach { builder.addDnsServer(it) }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            // Tünel trafiğini "ölçülü" saymayarak sistemin gereksiz
            // kısıtlama uygulamasını önler.
            builder.setMetered(false)
        }

        val fd = try {
            builder.establish()
        } catch (e: Exception) {
            Log.e(TAG, "tun arayüzü kurulamadı", e)
            stopSelf()
            return
        }

        if (fd == null) {
            Log.e(TAG, "establish() null döndü — VPN izni verilmemiş olabilir")
            stopSelf()
            return
        }
        tunInterface = fd

        startForeground(NOTIFICATION_ID, buildNotification())

        try {
            // FD'nin sahibi biziz; çekirdek onu kapatmaz. Bu, kontrollü
            // yeniden doğuşun tun arayüzünü koruyabilmesinin sebebidir.
            Dikeccore.start(configJson, fd.fd.toLong())
        } catch (e: Exception) {
            Log.e(TAG, "çekirdek başlatılamadı", e)
            stopTunnel()
            return
        }

        screenReceiver = ScreenStateReceiver().also { it.register(this) }
    }

    private fun stopTunnel() {
        screenReceiver?.unregister(this)
        screenReceiver = null

        try {
            Dikeccore.stop()
        } catch (e: Exception) {
            Log.e(TAG, "çekirdek durdurulurken hata", e)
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
