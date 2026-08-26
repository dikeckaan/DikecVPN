import NetworkExtension
import Dikeccore

/// Tünelin iOS tarafındaki ince kabuğu. Paket işleme yapmaz —
/// ağ ayarlarını uygular ve tun dosya tanıtıcısını Go çekirdeğine verir.
class PacketTunnelProvider: NEPacketTunnelProvider {

    private let probe = OSMemoryProbe()

    override func startTunnel(options: [String: NSObject]?) async throws {
        guard let configJSON = configString(from: options) else {
            throw TunnelError.missingConfiguration
        }

        // Bellek probe'u çekirdek başlamadan ÖNCE enjekte edilmeli;
        // watchdog aksi halde yerleşik tahmine düşer (spec Bölüm 4, Katman 2).
        DikeccoreSetMemoryProbe(probe)

        let settings = try TunnelNetworkSettingsBuilder.build(from: configJSON)
        try await setTunnelNetworkSettings(settings)

        guard let fd = tunnelFileDescriptor() else {
            throw TunnelError.tunnelDescriptorNotFound
        }

        var error: NSError?
        DikeccoreStart(configJSON, Int(fd), &error)
        if let error {
            throw error
        }

        DikeccoreSetScreenState(true)
    }

    override func stopTunnel(with reason: NEProviderStopReason) async {
        var error: NSError?
        DikeccoreStop(&error)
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

    /// Sistem, tünelin yeniden değerlendirilmesi gerektiğinde bunu çağırır —
    /// tipik olarak ağ yolu değiştiğinde. Tüneli YENİDEN KURMUYORUZ; yalnızca
    /// olayı kaydediyoruz ki Adım 7'deki doğrulama ölçülebilsin.
    override var reasserting: Bool {
        didSet {
            NSLog("[DikecVPN] reasserting=\(reasserting) — tünel korunuyor")
        }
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
}
