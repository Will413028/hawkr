import Foundation
import Security

struct KeychainError: Error, Equatable {
  let status: OSStatus
}

struct KeychainCalls: Sendable {
  var copy: @Sendable ([String: Any]) -> (OSStatus, Data?)
  var add: @Sendable ([String: Any]) -> OSStatus
  var update: @Sendable ([String: Any], [String: Any]) -> OSStatus
  var delete: @Sendable ([String: Any]) -> OSStatus

  static let system = KeychainCalls(
    copy: { query in
      var result: CFTypeRef?
      let status = SecItemCopyMatching(query as CFDictionary, &result)
      return (status, result as? Data)
    },
    add: { SecItemAdd($0 as CFDictionary, nil) },
    update: { SecItemUpdate($0 as CFDictionary, $1 as CFDictionary) },
    delete: { SecItemDelete($0 as CFDictionary) })
}

public struct KeychainSessionStore: SessionStore {
  private let calls: KeychainCalls

  public init() {
    self.init(calls: .system)
  }

  init(calls: KeychainCalls) {
    self.calls = calls
  }

  public func read() throws -> String? {
    let (status, data) = calls.copy(Self.readQuery())
    if status == errSecItemNotFound { return nil }
    try check(status)
    return data.flatMap { String(data: $0, encoding: .utf8) }
  }

  public func write(_ token: String) throws {
    let status = calls.update(Self.itemQuery(), Self.valueAttributes(token))
    guard status == errSecItemNotFound else { return try check(status) }
    try check(calls.add(Self.addQuery(token)))
  }

  public func delete() throws {
    let status = calls.delete(Self.itemQuery())
    if status != errSecItemNotFound { try check(status) }
  }

  private func check(_ status: OSStatus) throws {
    guard status == errSecSuccess else { throw KeychainError(status: status) }
  }

  static func itemQuery() -> [String: Any] {
    [
      kSecClass as String: kSecClassGenericPassword,
      kSecAttrService as String: "hawkr.session",
      kSecAttrAccount as String: "session-token",
      kSecAttrSynchronizable as String: false,
    ]
  }

  static func readQuery() -> [String: Any] {
    itemQuery().merging([
      kSecReturnData as String: true,
      kSecMatchLimit as String: kSecMatchLimitOne,
    ]) { $1 }
  }

  static func valueAttributes(_ token: String) -> [String: Any] {
    [
      kSecValueData as String: Data(token.utf8),
      kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
    ]
  }

  static func addQuery(_ token: String) -> [String: Any] {
    itemQuery().merging(valueAttributes(token)) { $1 }
  }
}
