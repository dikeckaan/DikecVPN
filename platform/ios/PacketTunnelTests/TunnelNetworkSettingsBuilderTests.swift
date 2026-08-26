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
