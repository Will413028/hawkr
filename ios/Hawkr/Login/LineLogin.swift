import HawkrKit
import LineSDK
import UIKit

struct LineLogin: LoginProviderSDK {
  init(channelID: String) {
    LoginManager.shared.setup(channelID: channelID, universalLinkURL: nil)
  }

  static func handle(_ url: URL) {
    _ = LoginManager.shared.application(UIApplication.shared, open: url)
  }

  func signIn(nonce: String) async -> ProviderSignInResult {
    guard let presenter = LoginProviders.presenter else { return .failed }
    var parameters = LoginManager.Parameters()
    parameters.IDTokenNonce = nonce
    let outcome = await withCheckedContinuation { continuation in
      let process = LoginManager.shared.login(
        permissions: [.openID, .profile], in: presenter, parameters: parameters
      ) { result in
        switch result {
        case .success(let login):
          if let idToken = login.accessToken.IDTokenRaw {
            continuation.resume(returning: ProviderSignInResult.idToken(idToken))
          } else {
            continuation.resume(returning: .failed)
          }
        case .failure(let error):
          continuation.resume(returning: error.isUserCancelled ? .cancelled : .failed)
        }
      }
      if process == nil {
        continuation.resume(returning: .failed)
      }
    }
    try? await LoginManager.shared.logout()
    return outcome
  }
}
