import Foundation
import NetworkExtension

/// Çekirdek yapılandırma JSON'undan NEPacketTunnelNetworkSettings üretir.
/// Android'deki TunnelSettings ile aynı işi yapar; ikisi de aynı JSON şemasını okur.
enum TunnelNetworkSettingsBuilder {

    static func build(from configJSON: String) throws -> NEPacketTunnelNetworkSettings {
        guard let data = configJSON.data(using: .utf8),
              let root = try JSONSerialization.jsonObject(with: data) as? [String: Any],
              let cfg = root["config"] as? [String: Any] else {
            throw TunnelError.missingConfiguration
        }

        let addresses = (cfg["addresses"] as? [String]) ?? []
        guard !addresses.isEmpty else {
            throw TunnelError.missingConfiguration
        }

        // Uzak adres bilgilendirme amaçlıdır; tünel uçları çekirdekte yönetilir.
        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "127.0.0.1")

        var ipv4Addresses: [String] = []
        var ipv4Masks: [String] = []
        for cidr in addresses {
            let parts = cidr.split(separator: "/")
            guard parts.count == 2, let prefix = Int(parts[1]) else { continue }
            let addr = String(parts[0])
            guard addr.contains(".") else { continue } // v0: yalnızca IPv4
            ipv4Addresses.append(addr)
            ipv4Masks.append(netmask(fromPrefix: prefix))
        }

        let ipv4 = NEIPv4Settings(addresses: ipv4Addresses, subnetMasks: ipv4Masks)

        var routes: [NEIPv4Route] = []
        if let peers = cfg["peers"] as? [[String: Any]] {
            for peer in peers {
                for allowed in (peer["allowed_ips"] as? [String]) ?? [] {
                    let parts = allowed.split(separator: "/")
                    guard parts.count == 2, let prefix = Int(parts[1]) else { continue }
                    let addr = String(parts[0])
                    guard addr.contains(".") else { continue }
                    routes.append(NEIPv4Route(
                        destinationAddress: addr,
                        subnetMask: netmask(fromPrefix: prefix)
                    ))
                }
            }
        }
        ipv4.includedRoutes = routes.isEmpty ? [NEIPv4Route.default()] : routes
        settings.ipv4Settings = ipv4

        if let dns = cfg["dns"] as? [String], !dns.isEmpty {
            settings.dnsSettings = NEDNSSettings(servers: dns)
        }

        let mtu = (root["mtu"] as? Int) ?? (cfg["mtu"] as? Int) ?? 1420
        settings.mtu = NSNumber(value: mtu)

        return settings
    }

    private static func netmask(fromPrefix prefix: Int) -> String {
        let clamped = max(0, min(32, prefix))
        let mask: UInt32 = clamped == 0 ? 0 : ~UInt32(0) << (32 - clamped)
        return "\((mask >> 24) & 0xFF).\((mask >> 16) & 0xFF).\((mask >> 8) & 0xFF).\(mask & 0xFF)"
    }
}
