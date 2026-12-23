import Connect
import Foundation
import Testing

@testable import HawkrKit

private struct Table: Decodable {
  let scenarios: [Scenario]
}

private struct Scenario: Decodable, Sendable, CustomTestStringConvertible {
  struct Method: Decodable {
    let idempotency: String
    let requestId: Bool
  }

  struct Info: Decodable {
    let reason: String
    let domain: String
  }

  struct Field: Decodable {
    let field: String
    let message: String?
  }

  struct Failure: Decodable {
    let code: String
    let noResponse: Bool?
    let errorInfo: Info?
    let localizedMessage: String?
    let badRequest: [Field]?
    let retryDelayMs: Int?
  }

  struct Input: Decodable {
    let method: Method
    let error: Failure
  }

  struct Expected: Decodable {
    let action: String
    let message: String??
    let retryDelayMs: Int??
    let reason: String?
    let fields: [Field]?

    enum CodingKeys: CodingKey {
      case action, message, retryDelayMs, reason, fields
    }

    init(from decoder: any Decoder) throws {
      let container = try decoder.container(keyedBy: CodingKeys.self)
      action = try container.decode(String.self, forKey: .action)
      message =
        container.contains(.message)
        ? .some(try container.decode(String?.self, forKey: .message)) : .none
      retryDelayMs =
        container.contains(.retryDelayMs)
        ? .some(try container.decode(Int?.self, forKey: .retryDelayMs)) : .none
      reason = try container.decodeIfPresent(String.self, forKey: .reason)
      fields = try container.decodeIfPresent([Field].self, forKey: .fields)
    }
  }

  let name: String
  let input: Input
  let expected: Expected

  var testDescription: String { name }

  static let all: [Scenario] = {
    var directory = URL(filePath: #filePath).deletingLastPathComponent()
    while directory.path != "/" {
      let file = directory.appending(path: "api/testdata/error-dispatch.json")
      if let data = try? Data(contentsOf: file) {
        return (try? JSONDecoder().decode(Table.self, from: data))?.scenarios ?? []
      }
      directory.deleteLastPathComponent()
    }
    return []
  }()
}

private let codes: [String: Code] = [
  "canceled": .canceled, "unknown": .unknown, "invalid_argument": .invalidArgument,
  "deadline_exceeded": .deadlineExceeded, "not_found": .notFound,
  "already_exists": .alreadyExists, "permission_denied": .permissionDenied,
  "resource_exhausted": .resourceExhausted, "failed_precondition": .failedPrecondition,
  "aborted": .aborted, "internal": .internalError, "unavailable": .unavailable,
  "unauthenticated": .unauthenticated,
]

private let levels: [String: IdempotencyLevel] = [
  "UNKNOWN": .unknown, "NO_SIDE_EFFECTS": .noSideEffects, "IDEMPOTENT": .idempotent,
]

@Suite struct ErrorDispatchTests {
  @Test func readsTheWholeSharedTable() {
    #expect(Scenario.all.count > 20)
  }

  @Test(arguments: Scenario.all)
  fileprivate func matchesTheSharedTable(scenario: Scenario) throws {
    let error = scenario.input.error
    let facts = ErrorFacts(
      code: try #require(codes[error.code]),
      noResponse: error.noResponse ?? false,
      idempotency: try #require(levels[scenario.input.method.idempotency]),
      hasRequestID: scenario.input.method.requestId,
      reason: error.errorInfo?.reason,
      reasonDomain: error.errorInfo?.domain,
      localizedMessage: error.localizedMessage,
      fieldErrors: (error.badRequest ?? []).map {
        FieldError(field: $0.field, message: $0.message)
      },
      retryDelayMilliseconds: error.retryDelayMs
    )
    let expected = scenario.expected

    var action: String
    var message: String?
    var delay: Int?
    var reason: String?
    var fields: [FieldError]?
    switch classify(facts) {
    case .ignore: action = "ignore"
    case .retry(let milliseconds): (action, delay) = ("retry", milliseconds)
    case .reauthenticate: action = "reauthenticate"
    case .reason(let known, _, let text):
      (action, reason, message) = ("reason", known.name, text)
    case .fields(let found, let text): (action, fields, message) = ("fields", found, text)
    case .message(let text): (action, message) = ("message", text)
    }

    #expect(action == expected.action)
    if let wanted = expected.message { #expect(message == wanted) }
    if let wanted = expected.retryDelayMs { #expect(delay == wanted) }
    if let wanted = expected.reason { #expect(reason == wanted) }
    if let wanted = expected.fields {
      #expect(fields == wanted.map { FieldError(field: $0.field, message: $0.message) })
    }
  }

  @Test(arguments: [Code.internalError, .unavailable, .unknown, .deadlineExceeded, .dataLoss])
  func serverFailuresDoNotSignOut(code: Code) {
    let facts = ErrorFacts(
      code: code, noResponse: false, idempotency: .unknown, hasRequestID: false)

    #expect(classify(facts) == .message(nil))
  }

  @Test(arguments: ["ERROR_REASON_UNSPECIFIED", "NOT_A_REASON", "1", "999", "versionConflict", ""])
  func ignoresAReasonOutsideTheContract(name: String) {
    let facts = ErrorFacts(
      code: .failedPrecondition, noResponse: false, idempotency: .unknown, hasRequestID: false,
      reason: name, reasonDomain: "hawkr", localizedMessage: "text")

    #expect(classify(facts) == .message("text"))
  }
}
