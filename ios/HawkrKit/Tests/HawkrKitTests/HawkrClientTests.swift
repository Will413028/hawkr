import Foundation
import HawkrAPI
import Testing

@testable import HawkrKit

private let baseURL = URL(string: "http://hawkr.test")!

@Suite struct HawkrClientTests {
  @Test func decodesEveryKindIncludingUnknown() async throws {
    let stub = try StubHTTPClient.ok(
      response([
        block(1, .collection, "collection"),
        block(2, .recommendedSellers, "sellers"),
        block(3, .posts, "posts"),
        block(4, .UNRECOGNIZED(99), "future"),
        block(5, .unspecified, "unset"),
      ]))
    let client = HawkrClient(
      baseURL: baseURL, language: "zh-TW", appVersion: "1.2.0", httpClient: stub)

    let feed = try await client.homeFeed()

    #expect(
      feed.blocks == [
        HomeBlock(position: 1, kind: .collection, title: "collection"),
        HomeBlock(position: 2, kind: .recommendedSellers, title: "sellers"),
        HomeBlock(position: 3, kind: .posts, title: "posts"),
        HomeBlock(position: 4, kind: .unknown, title: "future"),
        HomeBlock(position: 5, kind: .unknown, title: "unset"),
      ])
  }

  @Test(arguments: ["zh-TW", "en"])
  func sendsTheConfiguredLanguageWithAGETRequest(language: String) async throws {
    let stub = try StubHTTPClient.ok(response([]))
    let client = HawkrClient(
      baseURL: baseURL, language: language, appVersion: "1.2.0", httpClient: stub)

    _ = try await client.homeFeed()

    let request = try #require(stub.requests.first)
    #expect(request.headers["accept-language"] == [language])
    #expect(request.headers["accept-encoding"] == ["gzip"])
    #expect(request.method == .get)
    #expect(
      request.url.path == "/hawkr.discovery.v1alpha1.DiscoveryPublicService/ListHomeBlocks")
  }

  @Test func readsTheServerErrorCodeInsteadOfTheHTTPStatus() async throws {
    let stub = StubHTTPClient.failure(
      httpStatus: 400, json: #"{"code":"invalid_argument","message":"bad"}"#)
    let client = HawkrClient(
      baseURL: baseURL, language: "zh-TW", appVersion: "1.2.0", httpClient: stub)

    await #expect(throws: HawkrError(kind: .message, message: "參數錯誤", isInvalidArgument: true)) {
      try await client.homeFeed()
    }
  }

  @Test(arguments: [[:], ["content-encoding": ["gzip"]]])
  func reportsADroppedResponseBodyAsATransportError(encoding: [String: [String]]) async throws {
    let client = HawkrClient(
      baseURL: baseURL, language: "zh-TW", appVersion: "1.2.0",
      httpClient: StubHTTPClient.droppedBody(encoding: encoding), sleep: { _ in })

    await #expect(throws: HawkrError(kind: .retryable, message: "服務暫時不可用")) {
      try await client.homeFeed()
    }
  }

  @Test(arguments: [true, false])
  func reportsWhetherTheFeedIsPartial(partial: Bool) async throws {
    let stub = try StubHTTPClient.ok(response([], partial: partial))
    let client = HawkrClient(
      baseURL: baseURL, language: "zh-TW", appVersion: "1.2.0", httpClient: stub)

    #expect(try await client.homeFeed().isPartial == partial)
  }

  @Test func reportsARefusedConnectionAsATransportError() async throws {
    let client = HawkrClient(
      baseURL: URL(string: "http://127.0.0.1:1")!, language: "zh-TW", appVersion: "1.2.0",
      sleep: { _ in })

    await #expect(throws: HawkrError(kind: .retryable, message: "服務暫時不可用")) {
      try await client.homeFeed()
    }
  }
}
