import GoogleSignIn
import HawkrKit

struct GoogleLogin: LoginProviderSDK {
  init(_ settings: LoginSettings.Google) {
    GIDSignIn.sharedInstance.configuration = GIDConfiguration(
      clientID: settings.clientID, serverClientID: settings.serverClientID)
  }

  static func handle(_ url: URL) -> Bool {
    GIDSignIn.sharedInstance.handle(url)
  }

  func signIn(nonce: String) async -> ProviderSignInResult {
    guard let presenter = LoginProviders.presenter else { return .failed }
    let outcome = await withCheckedContinuation { continuation in
      GIDSignIn.sharedInstance.signIn(
        withPresenting: presenter, hint: nil, additionalScopes: nil, nonce: nonce
      ) { result, error in
        if let idToken = result?.user.idToken?.tokenString {
          continuation.resume(returning: ProviderSignInResult.idToken(idToken))
        } else if let error = error as NSError?, error.domain == kGIDSignInErrorDomain,
          error.code == GIDSignInError.canceled.rawValue
        {
          continuation.resume(returning: .cancelled)
        } else {
          continuation.resume(returning: .failed)
        }
      }
    }
    GIDSignIn.sharedInstance.signOut()
    return outcome
  }
}
