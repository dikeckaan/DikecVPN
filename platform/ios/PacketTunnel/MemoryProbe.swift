import Foundation
import os
import Dikeccore

/// Uzantının kullanabileceği kalan belleği ölçer.
///
/// `os_proc_available_memory()` tam bu iş için vardır ve Network Extension
/// süreçlerinde doğru değeri döner. Alternatif olan `task_info` ile RSS okumak
/// sistemin uygulayacağı limiti değil, yalnızca mevcut kullanımı gösterir.
final class OSMemoryProbe: NSObject, DikeccoreMemoryProbeProtocol {

    func availableBytes() -> Int64 {
        return Int64(os_proc_available_memory())
    }
}
