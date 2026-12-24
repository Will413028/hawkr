import Foundation
import Security
import Testing

@testable import HawkrKit

private final class Recorder: @unchecked Sendable {
  private let lock = NSLock()
  private var recorded: [String] = []

  var operations: [String] { lock.withLock { recorded } }

  func calls(
    copy: (OSStatus, Data?) = (errSecSuccess, nil), add: OSStatus = errSecSuccess,
    update: OSStatus = errSecSuccess, delete: OSStatus = errSecSuccess
  ) -> KeychainCalls {
    KeychainCalls(
      copy: { _ in self.record("copy", copy) },
      add: { _ in self.record("add", add) },
      update: { _, _ in self.record("update", update) },
      delete: { _ in self.record("delete", delete) })
  }

  private func record<Value>(_ operation: String, _ value: Value) -> Value {
    lock.withLock { recorded.append(operation) }
    return value
  }
}

private func text(_ query: [String: Any], _ key: CFString) -> String? {
  query[key as String] as? String
}

private func flag(_ query: [String: Any], _ key: CFString) -> Bool? {
  query[key as String] as? Bool
}

struct KeychainSessionStoreTests {
  @Test func identifiesOneItemThatNeverSyncs() {
    let query = KeychainSessionStore.itemQuery()

    #expect(text(query, kSecClass) == kSecClassGenericPassword as String)
    #expect(text(query, kSecAttrService) == "hawkr.session")
    #expect(text(query, kSecAttrAccount) == "session-token")
    #expect(flag(query, kSecAttrSynchronizable) == false)
  }

  @Test func readsTheDataOfThatItem() {
    let query = KeychainSessionStore.readQuery()

    #expect(flag(query, kSecReturnData) == true)
    #expect(text(query, kSecMatchLimit) == kSecMatchLimitOne as String)
    #expect(text(query, kSecAttrService) == "hawkr.session")
    #expect(flag(query, kSecAttrSynchronizable) == false)
  }

  @Test func storesTheTokenForThisDeviceOnly() {
    for query in [
      KeychainSessionStore.addQuery("token"), KeychainSessionStore.valueAttributes("token"),
    ] {
      #expect(
        text(query, kSecAttrAccessible)
          == kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly as String)
      #expect(query[kSecValueData as String] as? Data == Data("token".utf8))
    }
  }

  @Test func addsTheItemOnlyWhenThereIsNoneToUpdate() throws {
    let existing = Recorder()
    try KeychainSessionStore(calls: existing.calls()).write("token")
    let missing = Recorder()
    try KeychainSessionStore(calls: missing.calls(update: errSecItemNotFound)).write("token")

    #expect(existing.operations == ["update"])
    #expect(missing.operations == ["update", "add"])
  }

  @Test func treatsAMissingItemAsEmpty() throws {
    let store = KeychainSessionStore(
      calls: Recorder().calls(copy: (errSecItemNotFound, nil), delete: errSecItemNotFound))

    #expect(try store.read() == nil)
    try store.delete()
  }

  @Test func throwsWhenTheKeychainRefuses() {
    let status = errSecInteractionNotAllowed
    let store = KeychainSessionStore(
      calls: Recorder().calls(copy: (status, nil), update: status, delete: status))
    let failure = KeychainError(status: status)

    #expect(throws: failure) { try store.read() }
    #expect(throws: failure) { try store.write("token") }
    #expect(throws: failure) { try store.delete() }
  }
}
