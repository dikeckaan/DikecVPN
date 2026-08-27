package com.kaandikec.dikecvpn

import android.net.Network
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import org.mockito.Mockito.mock

class NetworkMonitorTest {

    @Test
    fun `kullanilabilir ag geri cagirmayi tetikler`() {
        var reported: Network? = null
        val monitor = NetworkMonitor { reported = it }
        val net = mock(Network::class.java)

        monitor.callback.onAvailable(net)

        assertEquals(net, reported)
    }

    @Test
    fun `ag kaybi null bildirir`() {
        var reported: Network? = mock(Network::class.java)
        val monitor = NetworkMonitor { reported = it }
        val net = mock(Network::class.java)

        monitor.callback.onAvailable(net)
        monitor.callback.onLost(net)

        assertNull(reported)
    }

    // Aynı ağ art arda bildirilirse setUnderlyingNetworks tekrar çağrılmamalı:
    // her çağrı sistem tarafında bir soket yeniden bağlama turu tetikler.
    @Test
    fun `ayni ag tekrar bildirilmez`() {
        var callCount = 0
        val monitor = NetworkMonitor { callCount++ }
        val net = mock(Network::class.java)

        monitor.callback.onAvailable(net)
        monitor.callback.onAvailable(net)

        assertEquals(1, callCount)
    }

    @Test
    fun `farkli ag yeni bildirim uretir`() {
        var callCount = 0
        val monitor = NetworkMonitor { callCount++ }

        monitor.callback.onAvailable(mock(Network::class.java))
        monitor.callback.onAvailable(mock(Network::class.java))

        assertEquals(2, callCount)
    }

    // Takip edilmekte olan ağdan farklı bir ağ için gelen onLost yoksayılmalı:
    // bu, o an aktif olmayan bir ağın kaybı hakkında yanlışlıkla null bildirip
    // tüneli koparmamızı önler.
    @Test
    fun `takip edilmeyen ag icin kayip yoksayilir`() {
        var callCount = 0
        val monitor = NetworkMonitor { callCount++ }
        val tracked = mock(Network::class.java)
        val other = mock(Network::class.java)

        monitor.callback.onAvailable(tracked)
        monitor.callback.onLost(other)

        assertEquals(1, callCount)
    }
}
