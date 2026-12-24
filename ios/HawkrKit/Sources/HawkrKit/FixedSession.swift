#if DEBUG
  import Foundation

  final class FixedSessionStore: SessionStore, @unchecked Sendable {
    private let lock = NSLock()
    private var token: String?

    init(token: String?) {
      self.token = token
    }

    func read() throws -> String? {
      lock.withLock { token }
    }

    func write(_ token: String) throws {
      lock.withLock { self.token = token }
    }

    func delete() throws {
      lock.withLock { token = nil }
    }
  }

  extension CurrentSession {
    public static func fixed(token: String?) -> CurrentSession {
      let defaults = UserDefaults(suiteName: "hawkr.fixed-responses")!
      defaults.set(true, forKey: initializedKey)
      return CurrentSession(store: FixedSessionStore(token: token), defaults: defaults)
    }
  }
#endif
