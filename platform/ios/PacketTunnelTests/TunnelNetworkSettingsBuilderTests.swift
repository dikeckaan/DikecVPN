import XCTest
@testable import PacketTunnel

/// NOT: Bu test dosyası bu makinede ÇALIŞTIRILAMADI — hiçbir iOS Simülatör
/// çalışma zamanı kurulu değil (bkz. görev raporu). Yalnızca derlendiği
/// doğrulandı; gerçek donanım/simülatör mevcut olduğunda çalıştırılmalıdır.
final class TunnelNetworkSettingsBuilderTests: XCTestCase {

    func testAllMalformedAddressesThrowsNoUsableAddress() {
        // "addresses" dizisi boş değil (üst kontrolü geçer) ama hiçbir girdi
        // CIDR biçiminde değil — hepsi ayrıştırma sırasında atlanır ve sonuçta
        // kullanılabilir IPv4 adresi kalmamalı.
        let json = """
        {"kind":"wireguard","config":{"addresses":["bozuk","yine-bozuk"]}}
        """

        XCTAssertThrowsError(try TunnelNetworkSettingsBuilder.build(from: json)) { error in
            guard case TunnelError.noUsableAddress(let field) = error else {
                return XCTFail("beklenen TunnelError.noUsableAddress, gelen: \(error)")
            }
            XCTAssertEqual(field, "addresses")
        }
    }

    func testOutOfRangePrefixThrowsInvalidPrefix() {
        // Biçimce IPv4 CIDR'a benziyor ama prefix 0-32 aralığının dışında —
        // sessizce /32'ye kırpılmak yerine reddedilmeli.
        let json = """
        {"kind":"wireguard","config":{"addresses":["10.0.0.1/99"]}}
        """

        XCTAssertThrowsError(try TunnelNetworkSettingsBuilder.build(from: json)) { error in
            guard case TunnelError.invalidPrefix(let raw) = error else {
                return XCTFail("beklenen TunnelError.invalidPrefix, gelen: \(error)")
            }
            XCTAssertEqual(raw, "10.0.0.1/99")
        }
    }

    func testNegativePrefixThrowsInvalidPrefix() {
        let json = """
        {"kind":"wireguard","config":{"addresses":["10.0.0.1/-1"]}}
        """

        XCTAssertThrowsError(try TunnelNetworkSettingsBuilder.build(from: json)) { error in
            guard case TunnelError.invalidPrefix = error else {
                return XCTFail("beklenen TunnelError.invalidPrefix, gelen: \(error)")
            }
        }
    }

    func testValidConfigBuildsExpectedNetmask() throws {
        let json = """
        {"kind":"wireguard","mtu":1420,"config":{"addresses":["10.0.0.5/24"]}}
        """

        let settings = try TunnelNetworkSettingsBuilder.build(from: json)

        XCTAssertEqual(settings.ipv4Settings?.addresses, ["10.0.0.5"])
        XCTAssertEqual(settings.ipv4Settings?.subnetMasks, ["255.255.255.0"])
        // peers/allowed_ips hiç verilmedi — bu meşru bir durumdur ve
        // varsayılan (tam tünel) rotaya düşmelidir, hataya değil.
        XCTAssertEqual(settings.ipv4Settings?.includedRoutes?.count, 1)
    }

    func testFullTunnelWithIPv6AllowedIPThrowsIPv6NotSupported() {
        // Standart tam-tünel peer değeri allowed_ips: ["0.0.0.0/0", "::/0"].
        // Eskiden ::/0 sessizce atlanıyor, ipv6Settings hiç kurulmuyordu —
        // kullanıcı "her şey tünelden geçiyor" sanırken IPv6 trafiği fiziksel
        // arayüzden sızıyordu. Artık bu açıkça reddedilmeli.
        let json = """
        {"kind":"wireguard","config":{"addresses":["10.0.0.5/24"],"peers":[{"allowed_ips":["0.0.0.0/0","::/0"]}]}}
        """

        XCTAssertThrowsError(try TunnelNetworkSettingsBuilder.build(from: json)) { error in
            guard case TunnelError.ipv6NotSupported(let field, let entry) = error else {
                return XCTFail("beklenen TunnelError.ipv6NotSupported, gelen: \(error)")
            }
            XCTAssertEqual(field, "peers[].allowed_ips")
            XCTAssertEqual(entry, "::/0")
        }
    }

    func testIPv4OnlyFullTunnelStillSucceeds() throws {
        // IPv4-only tam tünel (::/0 olmadan) hâlâ eskisi gibi çalışmalı —
        // bu sürümün IPv4-only kararı geri alınmıyor, yalnızca IPv6
        // varlığında sessiz kalmak yerine açıkça hata veriyor.
        let json = """
        {"kind":"wireguard","config":{"addresses":["10.0.0.5/24"],"peers":[{"allowed_ips":["0.0.0.0/0"]}]}}
        """

        let settings = try TunnelNetworkSettingsBuilder.build(from: json)

        XCTAssertEqual(settings.ipv4Settings?.includedRoutes?.count, 1)
    }

    func testIPv6AddressEntryThrowsIPv6NotSupported() {
        // "addresses" alanında bir IPv6 girdisi de aynı şekilde açıkça
        // reddedilmeli — sessizce atlanıp .noUsableAddress'e "düşürülmemeli".
        let json = """
        {"kind":"wireguard","config":{"addresses":["fd00::1/64"]}}
        """

        XCTAssertThrowsError(try TunnelNetworkSettingsBuilder.build(from: json)) { error in
            guard case TunnelError.ipv6NotSupported(let field, let entry) = error else {
                return XCTFail("beklenen TunnelError.ipv6NotSupported, gelen: \(error)")
            }
            XCTAssertEqual(field, "addresses")
            XCTAssertEqual(entry, "fd00::1/64")
        }
    }

    func testAllMalformedAllowedIPsThrowsNoUsableAddress() {
        // peers "allowed_ips" taşıyor ama hepsi ayrıştırılamıyor — bu, hiç
        // allowed_ips verilmemiş olmasından farklıdır ve tam tünele sessizce
        // genişlememelidir.
        let json = """
        {"kind":"wireguard","config":{"addresses":["10.0.0.5/24"],"peers":[{"allowed_ips":["bozuk"]}]}}
        """

        XCTAssertThrowsError(try TunnelNetworkSettingsBuilder.build(from: json)) { error in
            guard case TunnelError.noUsableAddress(let field) = error else {
                return XCTFail("beklenen TunnelError.noUsableAddress, gelen: \(error)")
            }
            XCTAssertEqual(field, "allowed_ips")
        }
    }
}
