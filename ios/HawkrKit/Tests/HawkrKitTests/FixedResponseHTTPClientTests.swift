import Foundation
import Testing

@testable import HawkrKit

private let path = "hawkr.catalog.v1alpha1.CatalogPublicService/ListCategories"

@Suite struct FixedResponseHTTPClientTests {
  private func client(_ json: String) throws -> HawkrClient {
    HawkrClient(
      baseURL: URL(string: "http://hawkr.test")!, language: "zh-TW", appVersion: "1.2.0",
      httpClient: try FixedResponseHTTPClient(json: json), sleep: { _ in })
  }

  @Test func answersByPathInOrderAndRepeatsTheLast() async throws {
    let client = try client(
      """
      {"\(path)": [
        {"categories": [{"id": "a", "name": "A"}]},
        {"categories": [{"id": "b", "name": "B"}]}
      ]}
      """)

    let ids = [
      try await client.categories().map(\.id), try await client.categories().map(\.id),
      try await client.categories().map(\.id),
    ]

    #expect(ids == [["a"], ["b"], ["b"]])
  }

  @Test func answersUnavailableForAnUnlistedPath() async throws {
    let client = try client("{}")

    let error = await #expect(throws: HawkrError.self) { try await client.categories() }

    #expect(error?.kind == .retryable)
  }

  @Test func rejectsAnUnknownPath() {
    #expect(throws: FixedResponseHTTPClient.ConfigurationError.unsupportedPath("x/Y")) {
      try FixedResponseHTTPClient(json: #"{"x/Y": {}}"#)
    }
  }
}
