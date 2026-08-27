import SwiftUI

/// Konteyner uygulama. Tünel mantığı barındırmaz — yalnızca Network
/// Extension'ı sistemin gerektirdiği şekilde bir uygulama içine taşır ve
/// App Group üzerinden `NEVPNConnection` ile uzantıya bağlanır.
@main
struct DikecVPNApp: App {
    var body: some Scene {
        WindowGroup {
            ContentView()
        }
    }
}
