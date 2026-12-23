import Connect
import Foundation
import HawkrAPI
import SwiftProtobuf
import Testing

@testable import HawkrKit

func detail(_ message: some SwiftProtobuf.Message) throws -> ConnectError.Detail {
  ConnectError.Detail(
    type: type(of: message).protoMessageName, payload: try message.serializedData())
}

func errorInfo(
  _ reason: String, domain: String = "hawkr", metadata: [String: String] = [:]
) -> Google_Rpc_ErrorInfo {
  .with {
    $0.reason = reason
    $0.domain = domain
    $0.metadata = metadata
  }
}

func localized(_ text: String) -> Google_Rpc_LocalizedMessage {
  .with {
    $0.locale = "zh-TW"
    $0.message = text
  }
}

func retryInfo(seconds: Int64, nanos: Int32 = 0) -> Google_Rpc_RetryInfo {
  .with {
    $0.retryDelay.seconds = seconds
    $0.retryDelay.nanos = nanos
  }
}

private func facts(of error: ConnectError) -> ErrorFacts {
  ErrorFacts(error, idempotency: .unknown, request: nil)
}

@Suite struct ConnectErrorFactsTests {
  @Test func readsTheReasonTextFieldsAndRetryInfoFromTheDetails() throws {
    let violation = Google_Rpc_BadRequest.FieldViolation.with {
      $0.field = "banner.title"
      $0.description_p = "dev"
      $0.localizedMessage = localized("標題 必填")
    }
    let error = ConnectError(
      code: .invalidArgument, message: "dev message",
      details: [
        try detail(errorInfo("VERSION_CONFLICT")),
        try detail(localized("已被修改")),
        try detail(Google_Rpc_BadRequest.with { $0.fieldViolations = [violation] }),
        try detail(retryInfo(seconds: 2, nanos: 500_000_000)),
      ])

    #expect(
      ErrorFacts(
        error, idempotency: .noSideEffects,
        request: Hawkr_Discovery_V1alpha1_ListHomeBlocksRequest())
        == ErrorFacts(
          code: .invalidArgument, noResponse: false, idempotency: .noSideEffects,
          hasRequestID: false, reason: "VERSION_CONFLICT", reasonDomain: "hawkr",
          localizedMessage: "已被修改",
          fieldErrors: [FieldError(field: "banner.title", message: "標題 必填")],
          retryDelayMilliseconds: 2500))
  }

  @Test func leavesAFieldWithoutLocalizedTextEmptyInsteadOfUsingTheDescription() throws {
    let violation = Google_Rpc_BadRequest.FieldViolation.with {
      $0.field = "banner.title"
      $0.description_p = "dev only"
    }
    let error = ConnectError(
      code: .invalidArgument, message: "x",
      details: [try detail(Google_Rpc_BadRequest.with { $0.fieldViolations = [violation] })])

    #expect(facts(of: error).fieldErrors == [FieldError(field: "banner.title", message: nil)])
  }

  @Test func countsOnlyAURLErrorAsNoResponse() {
    #expect(
      facts(
        of: ConnectError(
          code: .unknown, message: "x", exception: URLError(.badServerResponse))
      ).noResponse)
    #expect(!facts(of: ConnectError(code: .unavailable, message: "down")).noResponse)
    #expect(!facts(of: ConnectError(code: .unknown, message: "x")).noResponse)
    #expect(
      !facts(
        of: ConnectError(
          code: .internalError, message: "bad json", exception: CocoaError(.coderReadCorrupt))
      ).noResponse)
  }

  @Test func carriesOurMetadataToTheReasonDecision() throws {
    let metadata = ["prospectIds": "3,12,40"]
    let error = ConnectError(
      code: .failedPrecondition, message: "x",
      details: [try detail(errorInfo("PROSPECT_MATCH_FOUND", metadata: metadata))])

    #expect(facts(of: error).metadata == metadata)
    #expect(
      classify(facts(of: error))
        == .reason(
          ErrorReason(name: "PROSPECT_MATCH_FOUND"), metadata: metadata, message: nil))
  }

  @Test func hasNoMetadataForAnotherDomainOrWithoutErrorInfo() throws {
    let foreign = ConnectError(
      code: .failedPrecondition, message: "x",
      details: [
        try detail(errorInfo("PROSPECT_MATCH_FOUND", domain: "other", metadata: ["a": "1"]))
      ])

    #expect(facts(of: foreign).metadata == [:])
    #expect(facts(of: ConnectError(code: .internalError, message: "x")).metadata == [:])
  }

  @Test(arguments: [("", false), ("0b7c5e1a-4a0e-4d55-9d8e-0c5a3b1f2a11", true)])
  func treatsAnEmptyRequestIDAsUnset(requestID: String, expected: Bool) {
    let request = Hawkr_Chat_V1alpha1_SendMessageRequest.with { $0.requestID = requestID }
    let error = ConnectError(code: .unavailable, message: "x")

    #expect(
      ErrorFacts(error, idempotency: .unknown, request: request).hasRequestID == expected)
  }
}
