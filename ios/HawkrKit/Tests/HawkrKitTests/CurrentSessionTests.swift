import Foundation
import Testing

@testable import HawkrKit

@MainActor
struct CurrentSessionTests {
  @Test func deletesATokenLeftByAPreviousInstall() async {
    let store = MemorySessionStore("leftover")
    let defaults = emptyDefaults(initialized: false)

    let session = CurrentSession(store: store, defaults: defaults)

    #expect(await session.bearer() == nil)
    #expect(store.token == nil)
    #expect(defaults.bool(forKey: CurrentSession.initializedKey))
  }

  @Test func keepsTheTokenOnLaterLaunches() async {
    let defaults = emptyDefaults(initialized: false)
    let store = MemorySessionStore()
    _ = CurrentSession(store: store, defaults: defaults)
    try? store.write("token")

    let session = CurrentSession(store: store, defaults: defaults)

    #expect(await session.bearer() == "token")
  }

  @Test func ignoresTheOldTokenWhileItCannotBeDeleted() async throws {
    let store = MemorySessionStore("leftover")
    store.fail("delete")
    let defaults = emptyDefaults(initialized: false)

    let session = CurrentSession(store: store, defaults: defaults)
    try session.reload()

    #expect(await session.bearer() == nil)
    #expect(!defaults.bool(forKey: CurrentSession.initializedKey))
    store.fail()
    try session.reload()
    #expect(await session.bearer() == nil)
    #expect(store.token == nil)
  }

  @Test func keepsANewTokenStoredAfterAFailedCleanup() async throws {
    let store = MemorySessionStore("leftover")
    store.fail("delete")
    let defaults = emptyDefaults(initialized: false)
    try CurrentSession(store: store, defaults: defaults).save("new-token")
    store.fail()

    let session = CurrentSession(store: store, defaults: defaults)

    #expect(await session.bearer() == "new-token")
  }

  @Test func readsAgainAfterAFailedRead() async throws {
    let store = MemorySessionStore("token")
    store.fail("read")
    let session = CurrentSession(store: store, defaults: emptyDefaults(initialized: true))
    #expect(await session.bearer() == nil)

    store.fail()
    try session.reload()

    #expect(await session.bearer() == "token")
    #expect(store.token == "token")
  }

  @Test func keepsTheTokenWhenNothingCanBeReadBeforeTheFirstUnlock() async throws {
    let store = MemorySessionStore("token")
    store.fail("read")
    let defaults = emptyDefaults(initialized: false)

    let session = CurrentSession(store: store, defaults: defaults)

    #expect(!session.wasRead)
    #expect(store.token == "token")
    store.fail()
    defaults.set(true, forKey: CurrentSession.initializedKey)
    try session.reload()
    #expect(await session.bearer() == "token")
  }
}
