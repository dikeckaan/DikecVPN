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
            guard parts.count == 2 else { continue }
            let addr = String(parts[0])
            // v0: yalnızca IPv4 desteklenir (IPv6 yönlendirmesi v1.0 işi).
            // Bir IPv6 girdisini burada sessizce atlamak "bağlandı" derken
            // aslında hiç yapılandırılmamış bir arayüz bırakır — addresses
            // için bu, tam bir arıza demektir (aşağıdaki ipv4Addresses boş
            // kalır ve zaten .noUsableAddress fırlatılır), ama yine de erken
            // ve açık bir hata çağıranın kafa karışıklığını önler.
            guard !addr.contains(":") else {
                throw TunnelError.ipv6NotSupported(field: "addresses", entry: cidr)
            }
            guard addr.contains(".") else { continue }

            // Prefix, biçimce IPv4 CIDR'a benziyorsa artık sessizce atlanmaz:
            // sayısal değilse ya da 0-32 aralığı dışındaysa yapılandırma
            // bozuktur ve bunu ayırt etmeden devam etmek yanlış bir ağ
            // maskesiyle "bağlandı" göstermek demektir.
            guard let prefix = Int(parts[1]), (0...32).contains(prefix) else {
                throw TunnelError.invalidPrefix(cidr)
            }
            ipv4Addresses.append(addr)
            ipv4Masks.append(netmask(fromPrefix: prefix))
        }

        // Üstteki kontrol yalnızca ham JSON dizisinin boş olmadığını doğrular;
        // bu, ayrıştırma sonucunda gerçekten kullanılabilir bir adres kaldığını
        // doğrulamaz. İkisi farklı şeyleri kontrol eder — biri diğerinin yerini
        // tutmaz (spec Bölüm 3: sessizce "bağlandı" gösterip hiçbir yere
        // ulaşmayan bir tünel, açık bir hatadan çok daha kötü bir arızadır).
        guard !ipv4Addresses.isEmpty else {
            throw TunnelError.noUsableAddress(field: "addresses")
        }

        let ipv4 = NEIPv4Settings(addresses: ipv4Addresses, subnetMasks: ipv4Masks)

        var routes: [NEIPv4Route] = []
        var sawAllowedIPEntry = false
        if let peers = cfg["peers"] as? [[String: Any]] {
            for peer in peers {
                for allowed in (peer["allowed_ips"] as? [String]) ?? [] {
                    sawAllowedIPEntry = true
                    let parts = allowed.split(separator: "/")
                    guard parts.count == 2 else { continue }
                    let addr = String(parts[0])
                    // v0: yalnızca IPv4 desteklenir. "0.0.0.0/0", "::/0"
                    // standart tam-tünel çiftinde ::/0'ı burada sessizce
                    // atlamak, kullanıcı "her şey tünelden geçiyor" sanırken
                    // IPv6 trafiğinin fiziksel arayüzden sızmasına yol açar
                    // (spec Bölüm 3/6: sessiz bozulma, açık hatadan kötüdür).
                    // IPv6 desteği v1.0 işidir; burada IPv4-only kararı
                    // sessizce değil, açıkça reddederek uygulanır.
                    guard !addr.contains(":") else {
                        throw TunnelError.ipv6NotSupported(field: "peers[].allowed_ips", entry: allowed)
                    }
                    guard addr.contains(".") else { continue }
                    guard let prefix = Int(parts[1]), (0...32).contains(prefix) else {
                        throw TunnelError.invalidPrefix(allowed)
                    }
                    routes.append(NEIPv4Route(
                        destinationAddress: addr,
                        subnetMask: netmask(fromPrefix: prefix)
                    ))
                }
            }
        }

        if routes.isEmpty {
            // "peers hiç allowed_ips taşımıyordu" ile "allowed_ips vardı ama
            // hepsi reddedildi" farklı durumlardır: ilki meşru bir tam-tünel
            // varsayılanıdır, ikincisi bozuk bir yapılandırmayı sessizce tam
            // tünele genişletmek olur — trafiğin maruziyetini yanlışlıkla
            // artırır.
            if sawAllowedIPEntry {
                throw TunnelError.noUsableAddress(field: "allowed_ips")
            }
            ipv4.includedRoutes = [NEIPv4Route.default()]
        } else {
            ipv4.includedRoutes = routes
        }
        settings.ipv4Settings = ipv4

        if let dns = cfg["dns"] as? [String], !dns.isEmpty {
            settings.dnsSettings = NEDNSSettings(servers: dns)
        }

        let mtu = (root["mtu"] as? Int) ?? (cfg["mtu"] as? Int) ?? 1420
        settings.mtu = NSNumber(value: mtu)

        return settings
    }

    private static func netmask(fromPrefix prefix: Int) -> String {
        // Çağıranlar artık 0-32 aralığını doğruladıktan sonra buraya geliyor;
        // bu clamp yalnızca son çare bir güvenlik ağıdır, geçersiz girdiye
        // karşı tek savunma DEĞİLDİR.
        let clamped = max(0, min(32, prefix))
        let mask: UInt32 = clamped == 0 ? 0 : ~UInt32(0) << (32 - clamped)
        return "\((mask >> 24) & 0xFF).\((mask >> 16) & 0xFF).\((mask >> 8) & 0xFF).\(mask & 0xFF)"
    }
}
