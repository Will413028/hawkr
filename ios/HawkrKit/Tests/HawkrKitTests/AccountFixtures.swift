import Connect
import Foundation
import HawkrAPI

@testable import HawkrKit

let nonceMethod = "IssueAppLoginNonce"
let exchangeMethod = "ExchangeIdToken"
let sessionMethod = "GetSession"
let signOutMethod = "SignOut"
let profileMethod = "GetProfile"

final class MemorySessionStore: SessionStore, @unchecked Sendable {
  struct Failure: Error {}

  private let lock = NSLock()
  private var value: String?
  private var failing: Set<String> = []

  init(_ token: String? = nil) {
    value = token
  }

  var token: String? { lock.withLock { value } }

  func fail(_ operations: String...) {
    lock.withLock { failing = Set(operations) }
  }

  func read() throws -> String? {
    try lock.withLock {
      if failing.contains("read") { throw Failure() }
      return value
    }
  }

  func write(_ token: String) throws {
    try lock.withLock {
      if failing.contains("write") { throw Failure() }
      value = token
    }
  }

  func delete() throws {
    try lock.withLock {
      if failing.contains("delete") { throw Failure() }
      value = nil
    }
  }
}

func emptyDefaults(initialized: Bool) -> UserDefaults {
  let suite = "hawkr-auth-tests-\(UUID().uuidString)"
  let defaults = UserDefaults(suiteName: suite)!
  defaults.removePersistentDomain(forName: suite)
  if initialized { defaults.set(true, forKey: "sessionStoreInitialized") }
  return defaults
}

@MainActor
final class FakeProvider: LoginProviderSDK {
  var result: ProviderSignInResult
  var gate: Gate?
  private(set) var nonces: [String] = []

  init(_ result: ProviderSignInResult = .idToken("id-token")) {
    self.result = result
  }

  func signIn(nonce: String) async -> ProviderSignInResult {
    nonces.append(nonce)
    if nonces.count == 1 { await gate?.wait() }
    return result
  }
}

func client(_ server: TestServer, _ session: CurrentSession) -> HawkrClient {
  HawkrClient(
    baseURL: URL(string: "http://hawkr.test")!, language: "zh-TW", appVersion: "1.2.0",
    httpClient: server,
    token: session.bearer, sleep: { _ in })
}

func nonceReply(_ nonce: String = "nonce-1") -> HTTPResponse {
  var response = Hawkr_Identity_V1alpha1_IssueAppLoginNonceResponse()
  response.nonce = nonce
  return .message(response)
}

func exchangeReply(_ token: String) -> HTTPResponse {
  var response = Hawkr_Identity_V1alpha1_ExchangeIdTokenResponse()
  response.sessionToken = token
  return .message(response)
}

func sessionReply(_ suspension: Hawkr_Identity_V1alpha1_Suspension? = nil) -> HTTPResponse {
  var response = Hawkr_Identity_V1alpha1_GetSessionResponse()
  response.account.id = "account-1"
  if let suspension { response.suspension = suspension }
  return .message(response)
}

func profileReply(_ name: String = "小明") -> HTTPResponse {
  var response = Hawkr_Buyer_V1alpha1_GetProfileResponse()
  response.profile.displayName = name
  return .message(response)
}

func unauthenticated() -> HTTPResponse {
  .failed("unauthenticated", status: 401)
}

extension TestServer {
  func bearer(_ method: String, _ index: Int = 0) -> String? {
    let sent = headers(method)
    return sent.indices.contains(index) ? sent[index]["authorization"]?.first : nil
  }
}
