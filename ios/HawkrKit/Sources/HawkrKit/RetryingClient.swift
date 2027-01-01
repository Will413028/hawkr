import Connect
import Foundation
import SwiftProtobuf

struct RetryingClient: ProtocolClientInterface {
  let base: @Sendable (TimeInterval) -> any ProtocolClientInterface
  let timeout: TimeInterval
  let language: String
  let appVersion: String
  var token: @Sendable () async -> String?
  let sleep: @Sendable (Duration) async throws -> Void
  let jitter: @Sendable () -> Double
  var now: @Sendable () -> ContinuousClock.Instant = { ContinuousClock.now }

  private static let maximumRetries = 2

  func unary<Input: ProtobufMessage, Output: ProtobufMessage>(
    path: String,
    idempotencyLevel: IdempotencyLevel,
    request: Input,
    headers: Headers
  ) async -> ResponseMessage<Output> {
    let headers = await outgoing(headers)
    let deadline = now() + .seconds(timeout)
    var remaining = timeout
    var retries = 0
    while true {
      let response: ResponseMessage<Output> = await base(remaining).unary(
        path: path, idempotencyLevel: idempotencyLevel, request: request, headers: headers)
      guard let error = response.error else { return response }
      let facts = ErrorFacts(error, idempotency: idempotencyLevel, request: request)
      let decision = classify(facts)
      let failed = response.failing(
        with: HawkrError(facts: facts, decision: decision, language: language))
      guard case .retry(let delay) = decision, retries < Self.maximumRetries else { return failed }
      let wait = delay.map { Duration.milliseconds($0) } ?? backoff(retries)
      guard now() + wait < deadline else { return failed }
      try? await sleep(wait)
      retries += 1
      remaining = max((deadline - now()) / .seconds(1), 0.001)
    }
  }

  private func outgoing(_ headers: Headers) async -> Headers {
    var headers = identified(headers)
    headers["accept-language"] = [language]
    headers["authorization"] = await token().map { ["Bearer \($0)"] }
    return headers
  }

  private func identified(_ headers: Headers) -> Headers {
    var headers = headers
    headers["x-hawkr-client"] = ["ios/\(appVersion)"]
    return headers
  }

  private func backoff(_ retry: Int) -> Duration {
    let capped = Double(min(200 << retry, 2000))
    return .milliseconds(capped + capped * jitter())
  }

  @discardableResult
  func unary<Input: ProtobufMessage, Output: ProtobufMessage>(
    path: String,
    idempotencyLevel: IdempotencyLevel,
    request: Input,
    headers: Headers,
    completion: @escaping @Sendable (ResponseMessage<Output>) -> Void
  ) -> Cancelable {
    let task = Task {
      completion(
        await unary(
          path: path, idempotencyLevel: idempotencyLevel, request: request, headers: headers))
    }
    return Cancelable { task.cancel() }
  }

  func bidirectionalStream<Input: ProtobufMessage, Output: ProtobufMessage>(
    path: String,
    headers: Headers,
    onResult: @escaping @Sendable (StreamResult<Output>) -> Void
  ) -> any BidirectionalStreamInterface<Input> {
    base(timeout).bidirectionalStream(path: path, headers: identified(headers), onResult: onResult)
  }

  func clientOnlyStream<Input: ProtobufMessage, Output: ProtobufMessage>(
    path: String,
    headers: Headers,
    onResult: @escaping @Sendable (StreamResult<Output>) -> Void
  ) -> any ClientOnlyStreamInterface<Input> {
    base(timeout).clientOnlyStream(path: path, headers: identified(headers), onResult: onResult)
  }

  func serverOnlyStream<Input: ProtobufMessage, Output: ProtobufMessage>(
    path: String,
    headers: Headers,
    onResult: @escaping @Sendable (StreamResult<Output>) -> Void
  ) -> any ServerOnlyStreamInterface<Input> {
    base(timeout).serverOnlyStream(path: path, headers: identified(headers), onResult: onResult)
  }

  func bidirectionalStream<Input: ProtobufMessage, Output: ProtobufMessage>(
    path: String,
    headers: Headers
  ) -> any BidirectionalAsyncStreamInterface<Input, Output> {
    base(timeout).bidirectionalStream(path: path, headers: identified(headers))
  }

  func clientOnlyStream<Input: ProtobufMessage, Output: ProtobufMessage>(
    path: String,
    headers: Headers
  ) -> any ClientOnlyAsyncStreamInterface<Input, Output> {
    base(timeout).clientOnlyStream(path: path, headers: identified(headers))
  }

  func serverOnlyStream<Input: ProtobufMessage, Output: ProtobufMessage>(
    path: String,
    headers: Headers
  ) -> any ServerOnlyAsyncStreamInterface<Input, Output> {
    base(timeout).serverOnlyStream(path: path, headers: identified(headers))
  }
}

extension ResponseMessage {
  fileprivate func failing(with failure: HawkrError) -> ResponseMessage {
    guard let error else { return self }
    return ResponseMessage(
      code: code,
      headers: headers,
      result: .failure(
        ConnectError(
          code: error.code, message: error.message, exception: failure, details: error.details,
          metadata: error.metadata)),
      trailers: trailers
    )
  }
}
