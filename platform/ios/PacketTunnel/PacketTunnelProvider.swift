import NetworkExtension
import Dikeccore
import Network
import os

private let logger = Logger(subsystem: "com.kaandikec.dikecvpn", category: "tunnel")

/// Tünelin iOS tarafındaki ince kabuğu. Paket işleme yapmaz —
/// ağ ayarlarını uygular ve tun dosya tanıtıcısını Go çekirdeğine verir.
class PacketTunnelProvider: NEPacketTunnelProvider {

    private let probe = OSMemoryProbe()

    // Ağ yolu değişimini (Wi-Fi ↔ hücresel) yalnızca GÖZLEMLEMEK için.
    // reasserting özelliği burada işe yaramaz: NEPacketTunnelProvider'da bu
    // alanı sistem değil UZANTININ KENDİSİ yazar; hiçbir yerde ona atama
    // yapılmadığından didSet asla tetiklenmezdi. NWPathMonitor gerçek yol
    // değişimlerini bildirir (spec Bölüm 6 doğrulamasının — Adım 7 —
    // ölçebileceği şey budur). Tüneli YENİDEN KURMUYORUZ; yalnızca kaydediyoruz.
    private let pathMonitor = Network.NWPathMonitor()
    private let pathMonitorQueue = DispatchQueue(label: "com.kaandikec.dikecvpn.pathmonitor")

    override func startTunnel(options: [String: NSObject]?) async throws {
        guard let configJSON = configString(from: options) else {
            throw TunnelError.missingConfiguration
        }

        // Bellek probe'u çekirdek başlamadan ÖNCE enjekte edilmeli;
        // watchdog aksi halde yerleşik tahmine düşer (spec Bölüm 4, Katman 2).
        DikeccoreSetMemoryProbe(probe)
        logger.info("bellek probe'u enjekte edildi, ilk okuma: \(self.probe.availableBytes(), privacy: .public) bayt")

        let settings = try TunnelNetworkSettingsBuilder.build(from: configJSON)
        try await setTunnelNetworkSettings(settings)

        guard let fd = tunnelFileDescriptor() else {
            logger.error("tun dosya tanıtıcısı bulunamadı")
            throw TunnelError.tunnelDescriptorNotFound
        }
        logger.info("tun dosya tanıtıcısı bulundu: fd=\(fd, privacy: .public)")

        var error: NSError?
        DikeccoreStart(configJSON, Int(fd), &error)
        if let error {
            logger.error("DikeccoreStart başarısız: \(error.localizedDescription, privacy: .public)")
            throw error
        }
        logger.info("DikeccoreStart başarılı")

        DikeccoreSetScreenState(true)

        pathMonitor.pathUpdateHandler = { [weak self] path in
            self?.logPathChange(path)
        }
        pathMonitor.start(queue: pathMonitorQueue)
    }

    override func stopTunnel(with reason: NEProviderStopReason) async {
        pathMonitor.cancel()

        var error: NSError?
        DikeccoreStop(&error)
        if let error {
            logger.error("DikeccoreStop başarısız: \(error.localizedDescription, privacy: .public)")
        } else {
            logger.info("DikeccoreStop başarılı")
        }
    }

    /// NWPathMonitor'ın her ağ yolu değişiminde çağırdığı işleyici. Tüneli
    /// YENİDEN KURMUYORUZ; yalnızca gözlemliyoruz ki Adım 7'deki doğrulama
    /// ölçülebilsin — tünel korunuyor. Yalnızca arayüz TÜRÜ ve durum
    /// kaydedilir; hiçbir IP adresi, arayüz adı veya yapılandırmadan türetilen
    /// değer KAYDEDİLMEZ (spec Bölüm 8: sıfır veri toplama).
    private func logPathChange(_ path: Network.NWPath) {
        let interfaceType: String
        if path.usesInterfaceType(.wifi) {
            interfaceType = "wifi"
        } else if path.usesInterfaceType(.cellular) {
            interfaceType = "cellular"
        } else if path.usesInterfaceType(.wiredEthernet) {
            interfaceType = "ethernet"
        } else {
            interfaceType = "bilinmiyor"
        }
        logger.info("[DikecVPN] ağ yolu değişti: arayüz=\(interfaceType, privacy: .public) durum=\(String(describing: path.status), privacy: .public) — tünel korunuyor")
    }

    /// Ana uygulama, istatistikleri bu kanaldan okur. IPC koparsa tünel
    /// etkilenmez; yalnızca arayüz "durum bilinmiyor" gösterir (spec Bölüm 3).
    override func handleAppMessage(_ messageData: Data) async -> Data? {
        guard let command = String(data: messageData, encoding: .utf8) else {
            return nil
        }
        switch command {
        case "stats":
            return DikeccoreStatsJSON().data(using: .utf8)
        case "logs":
            return DikeccoreLogSnapshot().data(using: .utf8)
        case "screen:on":
            DikeccoreSetScreenState(true)
            return nil
        case "screen:off":
            DikeccoreSetScreenState(false)
            return nil
        default:
            return nil
        }
    }

    override func sleep() async {
        // Cihaz uykuya geçiyor: keepalive aralığı uzasın.
        DikeccoreSetScreenState(false)
    }

    override func wake() {
        DikeccoreSetScreenState(true)
    }

    private func configString(from options: [String: NSObject]?) -> String? {
        if let s = options?["config"] as? String {
            return s
        }
        let proto = protocolConfiguration as? NETunnelProviderProtocol
        return proto?.providerConfiguration?["config"] as? String
    }
}

enum TunnelError: Error {
    case missingConfiguration
    case tunnelDescriptorNotFound
    case noUsableAddress(field: String)
    case invalidPrefix(String)
    case ipv6NotSupported(field: String, entry: String)
}

extension TunnelError: LocalizedError {
    var errorDescription: String? {
        switch self {
        case .missingConfiguration:
            return "Yapılandırma eksik veya çözümlenemedi."
        case .tunnelDescriptorNotFound:
            return "Tün arayüzünün dosya tanıtıcısı bulunamadı."
        case .noUsableAddress(let field):
            return "\(field) alanındaki hiçbir girdi kullanılabilir bir IPv4 adresi üretmedi."
        case .invalidPrefix(let raw):
            return "\"\(raw)\" geçersiz bir prefix uzunluğu içeriyor (0-32 aralığında olmalı)."
        case .ipv6NotSupported(let field, let entry):
            return "\(field) alanındaki \"\(entry)\" bir IPv6 girdisi: bu sürümde IPv6 yönlendirmesi desteklenmiyor ve bu yapılandırma güvenli biçimde uygulanamaz."
        }
    }
}
