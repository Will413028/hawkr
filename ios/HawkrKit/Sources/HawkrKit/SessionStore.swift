public protocol SessionStore: Sendable {
  func read() throws -> String?
  func write(_ token: String) throws
  func delete() throws
}
