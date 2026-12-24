import HawkrDesign
import HawkrKit
import SwiftUI

@main
struct HawkrApp: App {
  @State private var home = HomeModel(client: AppConfiguration.makeClient())

  var body: some Scene {
    WindowGroup {
      HomeView(model: home)
        .tint(.brand)
    }
  }
}
