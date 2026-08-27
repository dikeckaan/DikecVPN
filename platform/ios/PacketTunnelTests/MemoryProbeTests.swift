import XCTest
import Dikeccore
@testable import PacketTunnel

final class MemoryProbeTests: XCTestCase {

    func testAvailableBytesIsPositive() {
        let probe = OSMemoryProbe()
        XCTAssertGreaterThan(probe.availableBytes(), 0,
            "os_proc_available_memory() pozitif bir değer dönmeli")
    }

    func testAvailableBytesIsStableAcrossCalls() {
        let probe = OSMemoryProbe()
        let first = probe.availableBytes()
        let second = probe.availableBytes()

        // Art arda iki ölçüm arasında büyük fark olmamalı (10MB tolerans).
        XCTAssertLessThan(abs(first - second), 10 * 1024 * 1024,
            "ardışık ölçümler tutarsız: \(first) vs \(second)")
    }

    func testProbeConformsToCoreProtocol() {
        // Derleme zamanı kontrolü: Go tarafındaki MemoryProbe arayüzüne uyum.
        let probe: DikeccoreMemoryProbeProtocol = OSMemoryProbe()
        XCTAssertNotNil(probe)
    }
}
