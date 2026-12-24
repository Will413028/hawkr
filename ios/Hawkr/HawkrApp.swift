import HawkrDesign
import HawkrKit
import SwiftUI

@main
struct HawkrApp: App {
  private let client = AppConfiguration.makeClient()

  var body: some Scene {
    WindowGroup {
      RootView(client: client)
        .tint(.brand)
    }
  }
}
