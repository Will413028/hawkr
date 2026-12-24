import Foundation
import HawkrUIText
import Observation

@MainActor
@Observable
public final class SearchModel {
  public enum Phase {
    case idle
    case suggesting([String])
    case results(ProductListModel)
  }

  public private(set) var text = ""
  public private(set) var isComposing = false
  public private(set) var phase = Phase.idle
  public private(set) var trending: [HashtagSummary] = []
  public let recent: RecentSearches
  private(set) var suggestionTask: Task<Void, Never>?
  private var generation = 0
  private let client: HawkrClient
  private let delay: Duration
  private let sleep: @Sendable (Duration) async throws -> Void

  public init(
    client: HawkrClient,
    recent: RecentSearches,
    delay: Duration = .milliseconds(300),
    sleep: @escaping @Sendable (Duration) async throws -> Void = { try await Task.sleep(for: $0) }
  ) {
    self.client = client
    self.recent = recent
    self.delay = delay
    self.sleep = sleep
  }

  public func update(text: String, isComposing: Bool) {
    let text = isComposing ? text : limited(text)
    guard text != self.text || isComposing != self.isComposing else { return }
    let query = normalized(text)
    let isSameQuery = !isComposing && !self.isComposing && query == normalized(self.text)
    self.text = text
    self.isComposing = isComposing
    if isSameQuery { return }
    stopSuggesting()
    if query.isEmpty {
      phase = .idle
    } else if !isComposing {
      suggest(query)
    }
  }

  public func submit(_ submitted: String? = nil) {
    let query = normalized(submitted ?? text)
    guard !query.isEmpty else { return }
    stopSuggesting()
    text = query
    isComposing = false
    recent.add(query)
    phase = .results(ProductListModel(source: .search(query: query), client: client))
  }

  public func loadTrending() async {
    guard let loaded = try? await client.trendingHashtags() else { return }
    trending = loaded
  }

  private func limited(_ text: String) -> String {
    String(
      String.UnicodeScalarView(
        text.unicodeScalars.prefix(catalogSearchProductsRequestQueryMaxRunes)))
  }

  private func normalized(_ text: String) -> String {
    limited(text.trimmingCharacters(in: .whitespacesAndNewlines))
      .trimmingCharacters(in: .whitespacesAndNewlines)
  }

  private func stopSuggesting() {
    generation += 1
    suggestionTask?.cancel()
  }

  private func suggest(_ query: String) {
    if case .suggesting = phase {} else { phase = .suggesting([]) }
    let current = generation
    suggestionTask = Task {
      try? await sleep(delay)
      guard current == generation else { return }
      let names = try? await client.productNameSuggestions(query: query)
      guard current == generation else { return }
      phase = .suggesting(names ?? [])
    }
  }
}
