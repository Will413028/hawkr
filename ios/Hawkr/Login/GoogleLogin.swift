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
    let outcome = await firstSignInResult { reply in
      GIDSignIn.sharedInstance.signIn(
        withPresenting: presenter, hint: nil, additionalScopes: nil, nonce: nonce
      ) { result, error in
        if let idToken = result?.user.idToken?.tokenString {
          reply(.idToken(idToken))
        } else if let error = error as NSError?, error.domain == kGIDSignInErrorDomain,
          error.code == GIDSignInError.canceled.rawValue
        {
          reply(.cancelled)
        } else {
          reply(.failed)
        }
      }
    }
    GIDSignIn.sharedInstance.signOut()
    return outcome
  }
}
