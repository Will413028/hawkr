import HawkrKit
import LineSDK
import UIKit

struct LineLogin: LoginProviderSDK {
  init(channelID: String) {
    LoginManager.shared.setup(channelID: channelID, universalLinkURL: nil)
    Self.revokeStoredToken()
  }

  static func handle(_ url: URL) {
    _ = LoginManager.shared.application(UIApplication.shared, open: url)
  }

  func signIn(nonce: String) async -> ProviderSignInResult {
    guard let presenter = LoginProviders.presenter else { return .failed }
    var parameters = LoginManager.Parameters()
    parameters.IDTokenNonce = nonce
    let outcome = await firstSignInResult { reply in
      let process = LoginManager.shared.login(
        permissions: [.openID, .profile], in: presenter, parameters: parameters
      ) { result in
        switch result {
        case .success(let login):
          reply(login.accessToken.IDTokenRaw.map { .idToken($0) } ?? .failed)
        case .failure(let error):
          reply(error.isUserCancelled ? .cancelled : .failed)
        }
      }
      if process == nil { reply(.failed) }
    }
    Self.revokeStoredToken()
    return outcome
  }

  private static func revokeStoredToken() {
    guard AccessTokenStore.shared.current != nil else { return }
    Task { try? await LoginManager.shared.logout() }
  }
}
