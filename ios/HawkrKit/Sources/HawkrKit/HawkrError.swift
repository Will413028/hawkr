import Connect
import HawkrUIText

public struct HawkrError: Error, Equatable, Sendable {
  public enum Kind: Equatable, Sendable {
    case canceled
    case retryable
    case reauthenticate
    case reason(ErrorReason, metadata: [String: String])
    case fields([FieldError])
    case message
  }

  public let kind: Kind
  public let message: String?
}

extension HawkrError {
  var rejectsPageToken: Bool {
    guard case .fields(let fields) = kind else { return false }
    return fields.contains { $0.field == "page_token" }
  }

  init(facts: ErrorFacts, decision: ErrorDecision, language: String) {
    let kind: Kind =
      switch decision {
      case .ignore: .canceled
      case .retry: .retryable
      case .reauthenticate: .reauthenticate
      case .reason(let reason, let metadata, _): .reason(reason, metadata: metadata)
      case .fields(let fields, _): .fields(fields)
      case .message: .message
      }
    let locale = UiLocale(rawValue: language) ?? .zhTw
    let message =
      kind == .canceled
      ? nil
      : facts.localizedMessage ?? commonError(facts.code, locale)
        ?? commonError(.internalError, locale)
    self.init(kind: kind, message: message)
  }
}
