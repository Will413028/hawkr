import HawkrKit
import SwiftUI

@main
struct HawkrApp: App {
  private let services: AppServices

  init() {
    let services = AppConfiguration.makeServices()
    self.services = services
    Task { await services.auth.restore() }
  }

  var body: some Scene {
    WindowGroup {
      RootView(services: services)
        .tint(.brand)
        .onOpenURL { LoginProviders.handle($0) }
    }
  }
}
