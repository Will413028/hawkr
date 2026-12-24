import Foundation
import Testing

@testable import HawkrKit

struct LoginSettingsTests {
  private static let complete = [
    "HawkrGoogleClientID": "123-abc.apps.googleusercontent.com",
    "HawkrGoogleServerClientID": "456-def.apps.googleusercontent.com",
    "HawkrGoogleURLScheme": "com.googleusercontent.apps.123-abc",
    "HawkrLineChannelID": "1234567890",
    "HawkrWebBaseURL": "http://localhost:3000",
  ]

  private func settings(_ values: [String: String]) -> LoginSettings {
    LoginSettings { values[$0] }
  }

  @Test func readsEveryValue() {
    let settings = settings(Self.complete)

    #expect(settings.google?.clientID == "123-abc.apps.googleusercontent.com")
    #expect(settings.google?.serverClientID == "456-def.apps.googleusercontent.com")
    #expect(settings.lineChannelID == "1234567890")
    #expect(settings.termsURL?.absoluteString == "http://localhost:3000/terms")
    #expect(settings.privacyURL?.absoluteString == "http://localhost:3000/privacy")
  }

  @Test func treatsMissingAndEmptyValuesAsNotConfigured() {
    for values in [[:], Self.complete.mapValues { _ in "" }] {
      let settings = settings(values)

      #expect(settings.google == nil)
      #expect(settings.lineChannelID == nil)
      #expect(settings.termsURL == nil)
      #expect(settings.privacyURL == nil)
    }
  }

  @Test(arguments: ["HawkrGoogleClientID", "HawkrGoogleServerClientID", "HawkrGoogleURLScheme"])
  func needsEveryGoogleValue(key: String) {
    var values = Self.complete
    values[key] = nil

    #expect(settings(values).google == nil)
    #expect(settings(values).lineChannelID == "1234567890")
  }

  @Test func rejectsAGoogleSchemeThatIsNotTheReversedClientID() {
    var values = Self.complete
    values["HawkrGoogleURLScheme"] = "com.googleusercontent.apps.999-zzz"

    #expect(settings(values).google == nil)
  }

  @Test func rejectsAWebAddressWithoutAHost() {
    var values = Self.complete
    values["HawkrWebBaseURL"] = "http:"

    #expect(settings(values).termsURL == nil)
  }

  @MainActor
  @Test func fixedSessionStartsFromTheGivenTokenAndStaysInMemory() throws {
    let session = CurrentSession.fixed(token: "fixed-token")

    #expect(session.token == "fixed-token")
    #expect(CurrentSession.fixed(token: nil).token == nil)
  }
}
