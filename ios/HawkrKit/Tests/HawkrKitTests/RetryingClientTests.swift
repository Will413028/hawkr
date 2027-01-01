import Connect
import Foundation
import HawkrAPI
import SwiftProtobuf
import Testing

@testable import HawkrKit

private let baseURL = URL(string: "http://hawkr.test")!

private final class Recorder<Value: Sendable>: @unchecked Sendable {
  private let lock = NSLock()
  private var recorded: [Value] = []

  var values: [Value] { lock.withLock { recorded } }

  @discardableResult
  func record(_ value: Value) -> Int {
    lock.withLock {
      recorded.append(value)
      return recorded.count
    }
  }
}

private final class Clock: @unchecked Sendable {
  private let lock = NSLock()
  private var instant = ContinuousClock.now

  var now: ContinuousClock.Instant { lock.withLock { instant } }

  func advance(by duration: Duration) {
    lock.withLock { instant += duration }
  }
}

private func failing(
  _ code: String, httpStatus: Int = 503, details: [ConnectError.Detail] = []
) -> StubHTTPClient {
  let encoded = details.map {
    #"{"type":"\#($0.type)","value":"\#($0.payload!.base64EncodedString())"}"#
  }.joined(separator: ",")
  return StubHTTPClient.failure(
    httpStatus: httpStatus,
    json: #"{"code":"\#(code)","message":"developer only","details":[\#(encoded)]}"#)
}

private func unavailable() -> StubHTTPClient { failing("unavailable") }

private func succeeding() throws -> StubHTTPClient {
  try StubHTTPClient.ok(response([]))
}

private func client(
  _ stub: any HTTPClientInterface,
  language: String = "zh-TW",
  token: @escaping @Sendable () async -> String? = { nil },
  timeout: TimeInterval = 15,
  slept: Recorder<Duration> = Recorder(),
  jitter: Double = 0
) -> RetryingClient {
  let clock = Clock()
  return RetryingClient(
    base: { remaining in
      ProtocolClient(
        httpClient: TransportErrorHTTPClient(base: stub),
        config: ProtocolClientConfig(
          host: baseURL.absoluteString, codec: ProtoCodec(), unaryGET: .alwaysEnabled,
          timeout: remaining))
    },
    timeout: timeout, language: language, appVersion: "1.2.0", token: token,
    sleep: {
      slept.record($0)
      clock.advance(by: $0)
    },
    jitter: { jitter }, now: { clock.now })
}

private func read(
  _ client: RetryingClient
) async -> ResponseMessage<Hawkr_Discovery_V1alpha1_ListHomeBlocksResponse> {
  await Hawkr_Discovery_V1alpha1_DiscoveryPublicServiceClient(client: client)
    .listHomeBlocks(request: .init(), headers: [:])
}

private func failure<Output>(_ response: ResponseMessage<Output>) -> HawkrError? {
  response.error?.exception as? HawkrError
}

@Suite struct RetryingClientTests {
  @Test(arguments: [(0.0, [200, 400]), (0.5, [300, 600])])
  func backsOffWithJitterAndStopsAtTheFirstSuccess(jitter: Double, waits: [Int]) async throws {
    let stub = StubHTTPClient(sequence: [unavailable(), unavailable(), try succeeding()])
    let slept = Recorder<Duration>()

    let result = await read(client(stub, slept: slept, jitter: jitter))

    #expect(result.error == nil)
    #expect(stub.requests.count == 3)
    #expect(slept.values == waits.map { .milliseconds($0) })
  }

  @Test func retriesTwiceAtMost() async {
    let stub = unavailable()

    let result = await read(client(stub))

    #expect(failure(result) == HawkrError(kind: .retryable, message: "服務暫時不可用"))
    #expect(stub.requests.count == 3)
  }

  @Test func waitsAsLongAsRetryInfoSays() async throws {
    let limited = failing("resource_exhausted", details: [try detail(retryInfo(seconds: 3))])
    let stub = StubHTTPClient(sequence: [limited, try succeeding()])
    let slept = Recorder<Duration>()

    let result = await read(client(stub, slept: slept))

    #expect(result.error == nil)
    #expect(stub.requests.count == 2)
    #expect(slept.values == [.seconds(3)])
  }

  @Test func givesUpAtOnceWhenRetryInfoOutlastsTheDeadline() async throws {
    let limited = failing(
      "resource_exhausted", httpStatus: 429, details: [try detail(retryInfo(seconds: 55))])
    let slept = Recorder<Duration>()

    let result = await read(client(limited, slept: slept))

    #expect(failure(result)?.kind == .retryable)
    #expect(limited.requests.count == 1)
    #expect(slept.values.isEmpty)
  }

  @Test func spendsOneDeadlineAcrossAllAttempts() async throws {
    let limited = failing("resource_exhausted", details: [try detail(retryInfo(seconds: 6))])

    _ = await read(client(limited))

    #expect(
      limited.requests.map { $0.headers["connect-timeout-ms"] } == [["15000"], ["9000"], ["3000"]])
  }

  @Test func aRequestCancelledAfterTheHeadersIsCanceledAndSentOnce() async {
    let stub = StubHTTPClient(
      response: HTTPResponse(
        code: .ok, headers: ["content-type": ["application/proto"]], message: nil, trailers: [:],
        error: URLError(.cancelled), tracingInfo: .init(httpStatus: 200)))

    let result = await read(client(stub))

    #expect(failure(result) == HawkrError(kind: .canceled, message: nil))
    #expect(stub.requests.count == 1)
  }

  @Test(arguments: [
    StubHTTPClient.droppedBody(encoding: [:]),
    StubHTTPClient.unreceived(code: .unknown, error: URLError(.badServerResponse)),
  ])
  func retriesWhenNoResponseArrives(lost: StubHTTPClient) async throws {
    let stub = StubHTTPClient(sequence: [lost, try succeeding()])

    let result = await read(client(stub))

    #expect(result.error == nil)
    #expect(stub.requests.count == 2)
  }

  @Test func sendsAnErrorThatCannotBeRetriedOnce() async {
    let stub = failing("invalid_argument", httpStatus: 400)

    let result = await read(client(stub))

    #expect(failure(result) == HawkrError(kind: .message, message: "參數錯誤", isInvalidArgument: true))
    #expect(stub.requests.count == 1)
  }

  @Test func readsTheErrorCodeInsteadOfTheHTTPStatus() async {
    let stub = failing("resource_exhausted", httpStatus: 429)

    let result = await read(client(stub))

    #expect(result.error?.code == .resourceExhausted)
    #expect(failure(result)?.kind == .message)
    #expect(stub.requests.count == 1)
  }

  @Test func doesNotRetryAWriteWithoutARequestID() async {
    let stub = unavailable()

    let result = await Hawkr_Identity_V1alpha1_IdentityAppServiceClient(client: client(stub))
      .signOut(request: .init(), headers: [:])

    #expect(failure(result)?.kind == .message)
    #expect(stub.requests.count == 1)
  }

  @Test(arguments: [("", 1), ("0b7c5e1a-4a0e-4d55-9d8e-0c5a3b1f2a11", 3)])
  func retriesAWriteOnlyWithARequestID(requestID: String, sends: Int) async {
    let stub = unavailable()

    _ = await Hawkr_Chat_V1alpha1_ChatAppServiceClient(client: client(stub))
      .sendMessage(request: .with { $0.requestID = requestID }, headers: [:])

    #expect(stub.requests.count == sends)
  }

  @Test func retriesAnIdempotentWrite() async {
    let stub = unavailable()

    _ = await Hawkr_Ordering_V1alpha1_OrderingAppServiceClient(client: client(stub))
      .cancelOrder(request: .init(), headers: [:])

    #expect(stub.requests.count == 3)
  }

  @Test(arguments: ["zh-TW", "en"])
  func sendsTheInterfaceLanguageOnEveryAttempt(language: String) async throws {
    let stub = StubHTTPClient(sequence: [unavailable(), try succeeding()])

    _ = await read(client(stub, language: language))

    #expect(stub.requests.map { $0.headers["accept-language"] } == [[language], [language]])
  }

  @Test func namesTheAppAndItsVersionOnEveryAttempt() async throws {
    let stub = StubHTTPClient(sequence: [unavailable(), try succeeding()])

    _ = await read(client(stub))

    #expect(stub.requests.map { $0.headers["x-hawkr-client"] } == [["ios/1.2.0"], ["ios/1.2.0"]])
  }

  @Test func namesTheAppOnAStream() {
    let stub = StreamCountingHTTPClient()

    let _: any ServerOnlyStreamInterface<Hawkr_Discovery_V1alpha1_ListHomeBlocksRequest> =
      client(stub).serverOnlyStream(path: "/x", headers: [:]) {
        (_: StreamResult<Hawkr_Discovery_V1alpha1_ListHomeBlocksResponse>) in
      }

    #expect(stub.opened.values.map { $0["x-hawkr-client"] } == [["ios/1.2.0"]])
  }

  @Test func sendsNoAuthorizationWithoutASession() async throws {
    let stub = try succeeding()

    _ = await read(client(stub))

    #expect(try #require(stub.requests.first).headers["authorization"] == nil)
  }

  @Test func keepsTheSameAccountForEveryAttempt() async throws {
    let stub = StubHTTPClient(sequence: [unavailable(), unavailable(), try succeeding()])
    let reads = Recorder<Void>()

    _ = await read(
      client(
        stub,
        token: {
          "token-\(reads.record(()))"
        }))

    #expect(
      stub.requests.map { $0.headers["authorization"] }
        == [["Bearer token-1"], ["Bearer token-1"], ["Bearer token-1"]])
  }

  @Test func keepsTheTokenAndTheDeveloperMessageOutOfTheError() async {
    let result = await read(
      client(failing("internal", httpStatus: 500), token: { "secret-token" }))

    let description = String(reflecting: result.error?.exception)
    #expect(!description.contains("secret-token"))
    #expect(!description.contains("developer only"))
    #expect(failure(result) == HawkrError(kind: .message, message: "系統錯誤"))
  }

  @Test func showsTheServerTextBeforeTheDefaultOne() async throws {
    let stub = failing("aborted", httpStatus: 409, details: [try detail(localized("已被修改"))])

    let result = await read(client(stub))

    #expect(failure(result) == HawkrError(kind: .message, message: "已被修改"))
  }

  @Test func asksToSignInAgainWhenUnauthenticated() async {
    let result = await read(client(failing("unauthenticated", httpStatus: 401)))

    #expect(failure(result) == HawkrError(kind: .reauthenticate, message: "未登入"))
  }

  @Test func reportsAnUndecodableSuccessAsASystemError() async {
    let stub = StubHTTPClient(
      response: HTTPResponse(
        code: .ok, headers: ["content-type": ["application/proto"]], message: Data([0xff]),
        trailers: [:], error: nil, tracingInfo: .init(httpStatus: 200)))

    let result = await read(client(stub))

    #expect(failure(result) == HawkrError(kind: .message, message: "系統錯誤"))
    #expect(stub.requests.count == 1)
  }

  @Test(.timeLimit(.minutes(1)))
  func stopsWaitingWhenTheCallerIsCancelled() async throws {
    let limited = failing("resource_exhausted", details: [try detail(retryInfo(seconds: 10))])
    let (sleeping, signal) = AsyncStream.makeStream(of: Void.self)
    var retrying = client(limited)
    retrying = RetryingClient(
      base: retrying.base, timeout: 15, language: "zh-TW", appVersion: "1.2.0", token: { nil },
      sleep: {
        signal.yield()
        try await Task.sleep(for: $0)
      },
      jitter: { 0 })

    let task = Task { [retrying] in await read(retrying) }
    for await _ in sleeping { break }
    task.cancel()
    let result = await task.value

    #expect(failure(result) == HawkrError(kind: .canceled, message: nil))
    #expect(limited.requests.count == 1)
  }

  @Test func doesNotRetryAStream() {
    let stub = StreamCountingHTTPClient()

    let _: any ServerOnlyStreamInterface<Hawkr_Discovery_V1alpha1_ListHomeBlocksRequest> =
      client(stub).serverOnlyStream(path: "/x", headers: [:]) {
        (_: StreamResult<Hawkr_Discovery_V1alpha1_ListHomeBlocksResponse>) in
      }

    #expect(stub.opened.values.count == 1)
  }
}

private final class StreamCountingHTTPClient: HTTPClientInterface {
  let opened = Recorder<Headers>()

  func unary(
    request: HTTPRequest<Data?>,
    onMetrics: @escaping @Sendable (HTTPMetrics) -> Void,
    onResponse: @escaping @Sendable (HTTPResponse) -> Void
  ) -> Cancelable {
    Cancelable {}
  }

  func stream(
    request: HTTPRequest<Data?>,
    responseCallbacks: ResponseCallbacks
  ) -> RequestCallbacks<Data> {
    opened.record(request.headers)
    responseCallbacks.receiveClose(.unavailable, [:], nil)
    return RequestCallbacks(cancel: {}, sendData: { _ in }, sendClose: {})
  }
}
