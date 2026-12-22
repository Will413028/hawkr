import Foundation
import HawkrKit

enum AppConfiguration {
  private static let language = "zh-TW"

  static func makeClient() -> HawkrClient {
    #if DEBUG
      if let json = ProcessInfo.processInfo.environment["HAWKR_HOME_BLOCKS_JSON"] {
        return fixedClient(homeBlocksJSON: json)
      }
    #endif
    return HawkrClient(baseURL: baseURL(), language: language)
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
    private static func fixedClient(homeBlocksJSON: String) -> HawkrClient {
      do {
        return HawkrClient(
          baseURL: baseURL(),
          language: language,
          httpClient: try FixedResponseHTTPClient(homeBlocksJSON: homeBlocksJSON))
      } catch {
        fatalError("HAWKR_HOME_BLOCKS_JSON is invalid: \(error)")
      }
    }
  #endif
}
