import Connect
import Foundation
import HawkrAPI
import Testing

@testable import HawkrKit

private final class UnansweringServer: @unchecked Sendable {
  enum Behaviour: Sendable {
    case silent
    case stallsAfterHeaders
  }

  private let listener: Int32
  private let lock = NSLock()
  private var connections: [Int32] = []
  let url: URL

  init(_ behaviour: Behaviour) throws {
    let listener = socket(AF_INET, SOCK_STREAM, 0)
    var address = sockaddr_in()
    address.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
    address.sin_family = sa_family_t(AF_INET)
    address.sin_addr.s_addr = inet_addr("127.0.0.1")
    var length = socklen_t(MemoryLayout<sockaddr_in>.size)
    let ready = withUnsafeMutablePointer(to: &address) {
      $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
        bind(listener, $0, length) == 0 && listen(listener, 8) == 0
          && getsockname(listener, $0, &length) == 0
      }
    }
    guard ready else { throw POSIXError(.EADDRNOTAVAIL) }
    self.listener = listener
    url = URL(string: "http://127.0.0.1:\(UInt16(bigEndian: address.sin_port))")!
    if behaviour == .stallsAfterHeaders {
      Thread.detachNewThread { [self] in
        while true {
          let connection = accept(listener, nil, nil)
          guard connection >= 0 else { return }
          lock.withLock { connections.append(connection) }
          var enabled: Int32 = 1
          setsockopt(
            connection, SOL_SOCKET, SO_NOSIGPIPE, &enabled, socklen_t(MemoryLayout<Int32>.size))
          var buffer = [UInt8](repeating: 0, count: 4096)
          _ = recv(connection, &buffer, buffer.count, 0)
          let head =
            "HTTP/1.1 200 OK\r\ncontent-type: application/proto\r\ncontent-length: 64\r\n\r\nab"
          _ = head.withCString { send(connection, $0, strlen($0), 0) }
        }
      }
    }
  }

  func stop() {
    close(listener)
    lock.withLock {
      for connection in connections {
        close(connection)
      }
    }
  }
}

private final class CountingHTTPClient: HTTPClientInterface, @unchecked Sendable {
  private let base = URLSessionHTTPClient()
  private let lock = NSLock()
  private var count = 0
  let sent: AsyncStream<Void>
  private let signal: AsyncStream<Void>.Continuation

  var sends: Int { lock.withLock { count } }

  init() {
    (sent, signal) = AsyncStream.makeStream(of: Void.self)
  }

  func unary(
    request: HTTPRequest<Data?>,
    onMetrics: @escaping @Sendable (HTTPMetrics) -> Void,
    onResponse: @escaping @Sendable (HTTPResponse) -> Void
  ) -> Cancelable {
    lock.withLock { count += 1 }
    let cancelable = base.unary(request: request, onMetrics: onMetrics, onResponse: onResponse)
    signal.yield()
    return cancelable
  }

  func stream(
    request: HTTPRequest<Data?>,
    responseCallbacks: ResponseCallbacks
  ) -> RequestCallbacks<Data> {
    base.stream(request: request, responseCallbacks: responseCallbacks)
  }
}

private func read(
  _ url: URL, through http: CountingHTTPClient, timeout: TimeInterval
) async -> ResponseMessage<Hawkr_Discovery_V1alpha1_ListHomeBlocksResponse> {
  let client = RetryingClient(
    base: { remaining in
      ProtocolClient(
        httpClient: TransportErrorHTTPClient(base: http),
        config: ProtocolClientConfig(
          host: url.absoluteString, codec: ProtoCodec(), unaryGET: .alwaysEnabled,
          timeout: remaining))
    },
    timeout: timeout, language: "zh-TW", appVersion: "1.2.0", token: { nil }, sleep: { _ in },
    jitter: { 0 })
  return await Hawkr_Discovery_V1alpha1_DiscoveryPublicServiceClient(client: client)
    .listHomeBlocks(request: .init(), headers: [:])
}

@Suite struct TransportTimingTests {
  @Test(
    .timeLimit(.minutes(1)),
    arguments: [UnansweringServer.Behaviour.silent, .stallsAfterHeaders])
  fileprivate func aTimeoutIsDeadlineExceededAndSentOnce(
    behaviour: UnansweringServer.Behaviour
  ) async throws {
    let server = try UnansweringServer(behaviour)
    defer { server.stop() }
    let http = CountingHTTPClient()

    let result = await read(server.url, through: http, timeout: 0.5)

    #expect(result.error?.code == .deadlineExceeded)
    #expect((result.error?.exception as? HawkrError)?.kind == .message)
    #expect(http.sends == 1)
  }

  @Test(.timeLimit(.minutes(1)))
  func aCancellationIsCanceledAndSentOnce() async throws {
    let server = try UnansweringServer(.silent)
    defer { server.stop() }
    let http = CountingHTTPClient()

    let task = Task { await read(server.url, through: http, timeout: 30) }
    for await _ in http.sent { break }
    task.cancel()
    let result = await task.value

    #expect(result.error?.code == .canceled)
    #expect(
      result.error?.exception as? HawkrError == HawkrError(kind: .canceled, message: nil))
    #expect(http.sends == 1)
  }

  @Test func theClientSendsTheFifteenSecondTimeout() async throws {
    let stub = try StubHTTPClient.ok(response([]))
    let client = HawkrClient(
      baseURL: URL(string: "http://hawkr.test")!, language: "zh-TW", appVersion: "1.2.0",
      httpClient: stub)

    _ = try await client.homeFeed()

    #expect(try #require(stub.requests.first).headers["connect-timeout-ms"] == ["15000"])
  }
}
