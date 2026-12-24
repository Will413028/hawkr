import Foundation

public struct LoginSettings: Equatable, Sendable {
  public struct Google: Equatable, Sendable {
    public let clientID: String
    public let serverClientID: String
  }

  public let google: Google?
  public let lineChannelID: String?
  public let termsURL: URL?
  public let privacyURL: URL?

  public init(value: (String) -> String?) {
    func read(_ key: String) -> String? {
      value(key).flatMap { $0.isEmpty ? nil : $0 }
    }
    if let clientID = read("HawkrGoogleClientID"),
      let serverClientID = read("HawkrGoogleServerClientID"),
      let scheme = read("HawkrGoogleURLScheme"),
      scheme.lowercased() == Self.reversed(clientID)
    {
      google = Google(clientID: clientID, serverClientID: serverClientID)
    } else {
      google = nil
    }
    lineChannelID = read("HawkrLineChannelID")
    let web = read("HawkrWebBaseURL").flatMap { URL(string: $0) }.flatMap {
      $0.host() == nil ? nil : $0
    }
    termsURL = web?.appending(path: "terms")
    privacyURL = web?.appending(path: "privacy")
  }

  private static func reversed(_ clientID: String) -> String {
    clientID.split(separator: ".").reversed().joined(separator: ".").lowercased()
  }
}
