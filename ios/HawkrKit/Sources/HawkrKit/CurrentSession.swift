import Foundation

@MainActor
public final class CurrentSession {
  static let initializedKey = "sessionStoreInitialized"

  private let store: any SessionStore
  private let defaults: UserDefaults
  private(set) var token: String?

  public init(store: any SessionStore, defaults: UserDefaults = .standard) {
    self.store = store
    self.defaults = defaults
    reload()
  }

  public nonisolated var bearer: @Sendable () async -> String? {
    { await self.token }
  }

  func reload() {
    guard token == nil else { return }
    if !defaults.bool(forKey: Self.initializedKey) {
      guard (try? store.delete()) != nil else { return }
      defaults.set(true, forKey: Self.initializedKey)
    }
    token = try? store.read()
  }

  func save(_ token: String) throws {
    try store.write(token)
    defaults.set(true, forKey: Self.initializedKey)
    self.token = token
  }

  func remove() throws {
    try store.delete()
    token = nil
  }

  func discard() {
    token = nil
    try? store.delete()
  }
}
