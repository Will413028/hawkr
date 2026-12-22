import Observation

@MainActor
@Observable
public final class HomeModel {
  public enum State: Equatable, Sendable {
    case loading
    case loaded([HomeBlock])
    case empty
    case failed
  }

  public private(set) var state = State.loading
  private let client: HawkrClient

  public init(client: HawkrClient) {
    self.client = client
  }

  public func load() async {
    state = .loading
    do {
      let feed = try await client.homeFeed()
      let blocks = feed.blocks.filter { $0.kind == .collection }
      if blocks.isEmpty {
        state = feed.isPartial ? .failed : .empty
      } else {
        state = .loaded(blocks)
      }
    } catch {
      guard !Task.isCancelled else { return }
      state = .failed
    }
  }
}
