import Foundation

/// NEPacketTunnelProvider, tun arayüzünün dosya tanıtıcısını doğrudan vermez.
/// Sürecin açık soketleri arasında `utun` ön ekli olanı bulmak, WireGuard'ın
/// resmi iOS istemcisinin de kullandığı yerleşik tekniktir.
///
/// - Returns: utun dosya tanıtıcısı, bulunamazsa nil.
func tunnelFileDescriptor() -> Int32? {
    var buf = [CChar](repeating: 0, count: Int(IFNAMSIZ))

    for fd: Int32 in 0...1024 {
        var len = socklen_t(buf.count)
        // SYSPROTO_CONTROL = 2, UTUN_OPT_IFNAME = 2
        let result = getsockopt(fd, 2, 2, &buf, &len)
        if result == 0, String(cString: buf).hasPrefix("utun") {
            return fd
        }
    }
    return nil
}
