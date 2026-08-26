package com.kaandikec.dikecvpn

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest

/**
 * Aktif ağı izler ve değiştiğinde bildirir.
 *
 * Amaç tüneli yeniden kurmak DEĞİL, yalnızca sisteme "tünel soketi artık şu
 * ağın üzerinden gitsin" demektir. WireGuard'ın kendi dolaşımı el sıkışmayı
 * korur; tam yeniden kurulum hem gecikme hem pil maliyetidir (spec Bölüm 6).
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
        val request = NetworkRequest.Builder()
            .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
            .build()
        cm.registerNetworkCallback(request, callback)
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
