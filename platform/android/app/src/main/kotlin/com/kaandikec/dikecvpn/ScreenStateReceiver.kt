package com.kaandikec.dikecvpn

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import com.kaandikec.dikeccore.Dikeccore

/**
 * Ekran durumunu çekirdeğe bildirir; adaptif keepalive bunu okur
 * (spec Bölüm 6). Bu yayınlar manifest'ten alınamaz, çalışma zamanında
 * kaydedilmelidir.
 */
class ScreenStateReceiver : BroadcastReceiver() {

    fun register(context: Context) {
        val filter = IntentFilter().apply {
            addAction(Intent.ACTION_SCREEN_ON)
            addAction(Intent.ACTION_SCREEN_OFF)
        }
        context.registerReceiver(this, filter)
    }

    fun unregister(context: Context) {
        try {
            context.unregisterReceiver(this)
        } catch (_: IllegalArgumentException) {
            // Zaten kayıtlı değildi.
        }
    }

    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            Intent.ACTION_SCREEN_ON -> Dikeccore.setScreenState(true)
            Intent.ACTION_SCREEN_OFF -> Dikeccore.setScreenState(false)
        }
    }
}
