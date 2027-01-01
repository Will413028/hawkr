import Foundation
import HawkrKit

@MainActor
struct AppServices {
  let client: HawkrClient
  let auth: AuthModel
  let settings: LoginSettings
}

enum AppConfiguration {
  static let language = "zh-TW"

  @MainActor
  static func makeServices() -> AppServices {
    let settings = LoginSettings {
      Bundle.main.object(forInfoDictionaryKey: $0) as? String
    }
    #if DEBUG
      let environment = ProcessInfo.processInfo.environment
      if let json = environment["HAWKR_FIXED_RESPONSES_JSON"] {
        let session = CurrentSession.fixed(token: environment["HAWKR_FIXED_SESSION_TOKEN"])
        let client = fixedClient(json: json, token: session.bearer)
        return AppServices(
          client: client, auth: AuthModel(client: client, session: session), settings: settings)
      }
    #endif
    let session = CurrentSession(store: KeychainSessionStore())
    let client = HawkrClient(
      baseURL: baseURL(), language: language, appVersion: appVersion(), token: session.bearer)
    let auth = AuthModel(
      client: client, session: session, providers: LoginProviders.make(settings))
    return AppServices(client: client, auth: auth, settings: settings)
  }

  private static func appVersion() -> String {
    guard
      let value = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
    else {
      fatalError("CFBundleShortVersionString is missing from the app bundle")
    }
    return value
  }

  private static func baseURL() -> URL {
    guard
      let value = Bundle.main.object(forInfoDictionaryKey: "HawkrBaseURL") as? String,
      let url = URL(string: value),
      url.host() != nil
    else {
      fatalError("HAWKR_BASE_URL is not set for this build configuration")
    }
    return url
  }

  #if DEBUG
    private static func fixedClient(
      json: String, token: @escaping @Sendable () async -> String?
    ) -> HawkrClient {
      do {
        return HawkrClient(
          baseURL: baseURL(),
          language: language,
          appVersion: appVersion(),
          httpClient: try FixedResponseHTTPClient(json: json),
          token: token)
      } catch {
        fatalError("HAWKR_FIXED_RESPONSES_JSON is invalid: \(error)")
      }
    }
  #endif
}
