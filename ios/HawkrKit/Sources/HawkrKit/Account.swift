import Foundation

public enum LoginProvider: CaseIterable, Hashable, Sendable {
  case google
  case line
}

public enum ProviderSignInResult: Equatable, Sendable {
  case idToken(String)
  case cancelled
  case failed
}

@MainActor
public protocol LoginProviderSDK {
  func signIn(nonce: String) async -> ProviderSignInResult
}

public struct AccountProfile: Equatable, Sendable {
  public let displayName: String
  public let avatar: ImageTemplate?

  public init(displayName: String, avatar: ImageTemplate?) {
    self.displayName = displayName
    self.avatar = avatar
  }
}

public struct Suspension: Equatable, Sendable {
  public let suspendedAt: Date
  public let category: String?
  public let reason: String?

  public init(suspendedAt: Date, category: String?, reason: String?) {
    self.suspendedAt = suspendedAt
    self.category = category
    self.reason = reason
  }
}
