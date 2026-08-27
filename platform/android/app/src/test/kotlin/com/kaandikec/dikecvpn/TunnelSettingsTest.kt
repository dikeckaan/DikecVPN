package com.kaandikec.dikecvpn

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class TunnelSettingsTest {

    private val validJson = """
        {
          "kind": "wireguard",
          "mtu": 1420,
          "config": {
            "private_key": "AAAA",
            "addresses": ["10.7.0.2/32"],
            "dns": ["1.1.1.1"],
            "peers": [{"allowed_ips": ["0.0.0.0/0"]}]
          }
        }
    """.trimIndent()

    @Test
    fun `adresi prefix uzunluguyla birlikte cozer`() {
        val s = TunnelSettings.fromJson(validJson)
        assertEquals(1, s.addresses.size)
        assertEquals("10.7.0.2", s.addresses[0].address)
        assertEquals(32, s.addresses[0].prefixLength)
    }

    @Test
    fun `mtu degerini okur`() {
        assertEquals(1420, TunnelSettings.fromJson(validJson).mtu)
    }

    @Test
    fun `mtu yoksa 1420 varsayilanini kullanir`() {
        val json = """{"kind":"wireguard","config":{"addresses":["10.0.0.2/32"],
            "peers":[{"allowed_ips":["0.0.0.0/0"]}]}}"""
        assertEquals(1420, TunnelSettings.fromJson(json).mtu)
    }

    @Test
    fun `allowed_ips degerlerini rota olarak toplar`() {
        val s = TunnelSettings.fromJson(validJson)
        assertEquals(1, s.routes.size)
        assertEquals("0.0.0.0", s.routes[0].address)
        assertEquals(0, s.routes[0].prefixLength)
    }

    @Test
    fun `dns sunucularini okur`() {
        assertEquals(listOf("1.1.1.1"), TunnelSettings.fromJson(validJson).dnsServers)
    }

    @Test
    fun `adres yoksa hata firlatir`() {
        val json = """{"kind":"wireguard","config":{"addresses":[],
            "peers":[{"allowed_ips":["0.0.0.0/0"]}]}}"""
        val e = assertThrows(IllegalArgumentException::class.java) {
            TunnelSettings.fromJson(json)
        }
        assertEquals(true, e.message!!.contains("addresses"))
    }

    @Test
    fun `bozuk cidr icin hata firlatir`() {
        val json = """{"kind":"wireguard","config":{"addresses":["10.0.0.2"],
            "peers":[{"allowed_ips":["0.0.0.0/0"]}]}}"""
        assertThrows(IllegalArgumentException::class.java) {
            TunnelSettings.fromJson(json)
        }
    }

    @Test
    fun `ipv4 icin gecersiz prefix araligi hata firlatir`() {
        val json = """{"kind":"wireguard","config":{"addresses":["10.0.0.2/999"],
            "peers":[{"allowed_ips":["0.0.0.0/0"]}]}}"""
        assertThrows(IllegalArgumentException::class.java) {
            TunnelSettings.fromJson(json)
        }
    }

    @Test
    fun `ipv6 adresini gecerli prefixle kabul eder`() {
        val json = """{"kind":"wireguard","config":{"addresses":["fd00::2/128"],
            "peers":[{"allowed_ips":["::/0"]}]}}"""
        val s = TunnelSettings.fromJson(json)
        assertEquals("fd00::2", s.addresses[0].address)
        assertEquals(128, s.addresses[0].prefixLength)
        assertEquals("::", s.routes[0].address)
        assertEquals(0, s.routes[0].prefixLength)
    }

    @Test
    fun `ip olmayan adres icin hata firlatir`() {
        val json = """{"kind":"wireguard","config":{"addresses":["not-an-ip/64"],
            "peers":[{"allowed_ips":["0.0.0.0/0"]}]}}"""
        assertThrows(IllegalArgumentException::class.java) {
            TunnelSettings.fromJson(json)
        }
    }
}
