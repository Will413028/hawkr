import Observation

@MainActor
@Observable
public final class CategoriesModel {
  public enum State: Equatable, Sendable {
    case loading
    case loaded([ProductCategory])
    case empty
    case failed
  }

  public private(set) var state = State.loading
  private let client: HawkrClient

  public init(client: HawkrClient) {
    self.client = client
  }

  public func load() async {
    if state == .failed { state = .loading }
    do {
      let categories = try await client.categories()
      state = categories.isEmpty ? .empty : .loaded(categories)
    } catch {
      guard !Task.isCancelled, !hasContent else { return }
      state = .failed
    }
  }

  private var hasContent: Bool {
    if case .loaded = state { true } else { false }
  }
}
