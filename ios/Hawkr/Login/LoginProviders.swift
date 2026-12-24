import HawkrKit
import UIKit

enum LoginProviders {
  @MainActor
  static func make(_ settings: LoginSettings) -> [LoginProvider: any LoginProviderSDK] {
    var providers: [LoginProvider: any LoginProviderSDK] = [:]
    if let google = settings.google {
      providers[.google] = GoogleLogin(google)
    }
    if let channelID = settings.lineChannelID {
      providers[.line] = LineLogin(channelID: channelID)
    }
    return providers
  }

  @MainActor
  static func handle(_ url: URL) {
    if GoogleLogin.handle(url) { return }
    LineLogin.handle(url)
  }

  @MainActor
  static var presenter: UIViewController? {
    var controller = UIApplication.shared.connectedScenes
      .compactMap { $0 as? UIWindowScene }
      .flatMap(\.windows)
      .first(where: \.isKeyWindow)?
      .rootViewController
    while let presented = controller?.presentedViewController {
      controller = presented
    }
    if controller?.isBeingDismissed == true { return nil }
    return controller
  }
}
