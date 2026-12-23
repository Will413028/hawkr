import Foundation
import HawkrAPI
import Testing

@testable import HawkrKit

@MainActor
@Suite struct HomeModelTests {
  private func model(_ stub: StubHTTPClient) -> HomeModel {
    HomeModel(
      client: HawkrClient(
        baseURL: URL(string: "http://hawkr.test")!, language: "zh-TW", httpClient: stub,
        sleep: { _ in }))
  }

  @Test func startsLoading() throws {
    let model = model(try StubHTTPClient.ok(response([])))

    #expect(model.state == .loading)
  }

  @Test func showsOnlyCollectionBlocks() async throws {
    let model = model(
      try StubHTTPClient.ok(
        response([
          block(1, .collection, "first"),
          block(2, .recommendedSellers, "sellers"),
          block(3, .posts, "posts"),
          block(4, .UNRECOGNIZED(99), "future"),
          block(5, .collection, "second"),
        ])))

    await model.load()

    #expect(
      model.state
        == .loaded([
          HomeBlock(position: 1, kind: .collection, title: "first"),
          HomeBlock(position: 5, kind: .collection, title: "second"),
        ]))
  }

  @Test func isEmptyWithoutCollectionBlocks() async throws {
    let model = model(try StubHTTPClient.ok(response([block(1, .posts, "posts")])))

    await model.load()

    #expect(model.state == .empty)
  }

  @Test func failsWhenAPartialResponseHasNoCollectionBlocks() async throws {
    let model = model(
      try StubHTTPClient.ok(response([block(1, .posts, "posts")], partial: true)))

    await model.load()

    #expect(model.state == .failed)
  }

  @Test func showsTheCollectionBlocksOfAPartialResponse() async throws {
    let model = model(
      try StubHTTPClient.ok(response([block(1, .collection, "first")], partial: true)))

    await model.load()

    #expect(model.state == .loaded([HomeBlock(position: 1, kind: .collection, title: "first")]))
  }

  @Test func failsWhenTheServerReturnsAnError() async {
    let model = model(StubHTTPClient.failure(httpStatus: 503, json: #"{"code":"unavailable"}"#))

    await model.load()

    #expect(model.state == .failed)
  }

  @Test func keepsLoadingWhenTheTaskIsCancelled() async throws {
    let model = model(try StubHTTPClient.ok(response([])))

    let task = Task {
      await model.load()
    }
    task.cancel()
    await task.value

    #expect(model.state == .loading)
  }
}
