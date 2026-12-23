import Connect
import Foundation
import HawkrAPI

public struct ErrorReason: Hashable, Sendable {
  public let name: String

  public init(name: String) {
    self.name = name
  }
}

public struct FieldError: Equatable, Sendable {
  public let field: String
  public let message: String?

  public init(field: String, message: String?) {
    self.field = field
    self.message = message
  }
}

struct ErrorFacts: Equatable, Sendable {
  var code: Code
  var noResponse: Bool
  var idempotency: IdempotencyLevel
  var hasRequestID: Bool
  var reason: String?
  var reasonDomain: String?
  var metadata: [String: String] = [:]
  var localizedMessage: String?
  var fieldErrors: [FieldError] = []
  var retryDelayMilliseconds: Int?
}

enum ErrorDecision: Equatable, Sendable {
  case ignore
  case retry(delayMilliseconds: Int?)
  case reauthenticate
  case reason(ErrorReason, metadata: [String: String], message: String?)
  case fields([FieldError], message: String?)
  case message(String?)
}

let errorDomain = "hawkr"

func classify(_ facts: ErrorFacts) -> ErrorDecision {
  if facts.code == .canceled { return .ignore }
  let safe = facts.idempotency != .unknown || facts.hasRequestID
  let retryable =
    facts.code == .unavailable
    || facts.noResponse
    || (facts.code == .resourceExhausted && facts.retryDelayMilliseconds != nil)
    || (facts.code == .aborted && facts.hasRequestID && facts.reasonDomain == errorDomain
      && facts.reason == "REQUEST_IN_PROGRESS")
  if safe && retryable {
    return .retry(delayMilliseconds: facts.retryDelayMilliseconds)
  }
  if facts.code == .unauthenticated { return .reauthenticate }
  if facts.reasonDomain == errorDomain, let reason = knownReason(facts.reason) {
    return .reason(reason, metadata: facts.metadata, message: facts.localizedMessage)
  }
  if !facts.fieldErrors.isEmpty {
    return .fields(facts.fieldErrors, message: facts.localizedMessage)
  }
  return .message(facts.localizedMessage)
}

private func knownReason(_ name: String?) -> ErrorReason? {
  guard let name,
    let json = try? JSONEncoder().encode(["reason": name]),
    let probe = try? Hawkr_Assistant_V1alpha1_AssistantStreamError(jsonUTF8Data: json)
  else { return nil }
  switch probe.reason {
  case .unspecified, .UNRECOGNIZED: return nil
  default: return ErrorReason(name: name)
  }
}
