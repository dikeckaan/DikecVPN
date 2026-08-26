package com.kaandikec.dikecvpn

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network

/**
 * Aktif ağı izler ve değiştiğinde bildirir.
 *
 * Amaç tüneli yeniden kurmak DEĞİL, yalnızca sisteme "tünel soketi artık şu
 * ağın üzerinden gitsin" demektir. WireGuard'ın kendi dolaşımı el sıkışmayı
 * korur; tam yeniden kurulum hem gecikme hem pil maliyetidir (spec Bölüm 6).
 *
 * registerDefaultNetworkCallback KULLANILIR — registerNetworkCallback +
 * capability filtresi DEĞİL. İkincisi filtreye uyan HER ağ için onAvailable
 * çağırır; Wi-Fi etkinken arka planda bağlı kalan hücresel de dahil, ve
 * ikisi arasında hiçbir sıralama garantisi yoktur. Bu, tünelin Wi-Fi
 * aktifken sessizce hücresele kayıp orada saplanmasına yol açabilir — tam
 * da bu görevin önlemeye çalıştığı şey. registerDefaultNetworkCallback ise
 * sistemin TEK varsayılan ağını izler, bu yüzden NOT_VPN filtresine de
 * artık gerek yoktur: sistemin varsayılan ağı, bu uygulamanın kendi VPN
 * arayüzü olamaz. Filtreyi geri eklemeyin.
 */
class NetworkMonitor(private val onNetworkChanged: (Network?) -> Unit) {

    private var lastNetwork: Network? = null

    /** Testlerin doğrudan tetikleyebilmesi için görünür. */
    val callback = object : ConnectivityManager.NetworkCallback() {

        override fun onAvailable(network: Network) {
            if (lastNetwork == network) return
            lastNetwork = network
            onNetworkChanged(network)
        }

        override fun onLost(network: Network) {
            if (lastNetwork != network) return
            lastNetwork = null
            onNetworkChanged(null)
        }
    }

    fun start(context: Context) {
        val cm = context.getSystemService(ConnectivityManager::class.java)
        cm.registerDefaultNetworkCallback(callback)
    }

    fun stop(context: Context) {
        val cm = context.getSystemService(ConnectivityManager::class.java)
        try {
            cm.unregisterNetworkCallback(callback)
        } catch (_: IllegalArgumentException) {
            // Zaten kayıtlı değildi.
        }
    }
}
