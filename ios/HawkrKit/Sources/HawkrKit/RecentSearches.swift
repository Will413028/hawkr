import Foundation
import Observation

@MainActor
@Observable
public final class RecentSearches {
  private static let key = "recentSearches"
  private static let limit = 10

  public private(set) var items: [String]
  private let defaults: UserDefaults

  public init(defaults: UserDefaults = .standard) {
    self.defaults = defaults
    items = defaults.stringArray(forKey: Self.key) ?? []
  }

  public func add(_ query: String) {
    let query = query.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !query.isEmpty else { return }
    save(Array(([query] + items.filter { $0 != query }).prefix(Self.limit)))
  }

  public func remove(_ query: String) {
    save(items.filter { $0 != query })
  }

  public func removeAll() {
    save([])
  }

  private func save(_ next: [String]) {
    items = next
    defaults.set(next, forKey: Self.key)
  }
}
