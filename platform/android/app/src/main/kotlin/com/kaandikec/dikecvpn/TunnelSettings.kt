package com.kaandikec.dikecvpn

import org.json.JSONObject

/**
 * VpnService.Builder'ın ihtiyaç duyduğu ağ ayarları.
 * Çekirdek yapılandırmasından türetilir; protokolden bağımsızdır.
 */
data class TunnelSettings(
    val mtu: Int,
    val addresses: List<Cidr>,
    val routes: List<Cidr>,
    val dnsServers: List<String>,
) {
    data class Cidr(val address: String, val prefixLength: Int)

    companion object {
        private const val DEFAULT_MTU = 1420

        fun fromJson(json: String): TunnelSettings {
            val root = JSONObject(json)
            val cfg = root.optJSONObject("config")
                ?: throw IllegalArgumentException("config alanı zorunlu")

            val addresses = parseCidrList(cfg.optJSONArray("addresses"), "addresses")
            require(addresses.isNotEmpty()) { "addresses en az bir CIDR içermeli" }

            val routes = mutableListOf<Cidr>()
            val peers = cfg.optJSONArray("peers")
            if (peers != null) {
                for (i in 0 until peers.length()) {
                    val peer = peers.getJSONObject(i)
                    routes += parseCidrList(peer.optJSONArray("allowed_ips"), "allowed_ips")
                }
            }
            require(routes.isNotEmpty()) { "allowed_ips en az bir CIDR içermeli" }

            val dns = mutableListOf<String>()
            cfg.optJSONArray("dns")?.let { arr ->
                for (i in 0 until arr.length()) dns += arr.getString(i)
            }

            val mtu = when {
                root.optInt("mtu", 0) > 0 -> root.getInt("mtu")
                cfg.optInt("mtu", 0) > 0 -> cfg.getInt("mtu")
                else -> DEFAULT_MTU
            }

            return TunnelSettings(mtu, addresses, routes, dns)
        }

        private fun parseCidrList(arr: org.json.JSONArray?, field: String): List<Cidr> {
            if (arr == null) return emptyList()
            return (0 until arr.length()).map { i ->
                val raw = arr.getString(i)
                val parts = raw.split("/")
                require(parts.size == 2) {
                    "$field girdisi \"$raw\" CIDR biçiminde olmalı (adres/uzunluk)"
                }
                val prefix = parts[1].toIntOrNull()
                    ?: throw IllegalArgumentException("$field girdisi \"$raw\" geçersiz prefix taşıyor")
                Cidr(parts[0], prefix)
            }
        }
    }
}
