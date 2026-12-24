import Connect
import Foundation
import HawkrAPI
import HawkrUIText
import SwiftProtobuf
import Testing

@testable import HawkrKit

@MainActor
@Suite(.timeLimit(.minutes(1))) struct AuthModelTests {
  private let server = TestServer()
  private let google = FakeProvider()

  private let profile = AccountProfile(displayName: "小明", avatar: nil)

  init() {
    server.on(nonceMethod, nonceReply())
    server.on(exchangeMethod, exchangeReply("new-token"))
    server.on(sessionMethod, sessionReply())
    server.on(profileMethod, profileReply())
    server.on(signOutMethod, .message(Hawkr_Identity_V1alpha1_SignOutResponse()))
  }

  private func model(
    _ store: MemorySessionStore, defaults: UserDefaults = emptyDefaults(initialized: true)
  ) -> AuthModel {
    let session = CurrentSession(store: store, defaults: defaults)
    return AuthModel(
      client: client(server, session), session: session, providers: [.google: google])
  }

  private func signedIn(_ store: MemorySessionStore) async -> AuthModel {
    let model = model(store)
    await model.restore()
    return model
  }

  private func profileCall(_ model: AuthModel) async throws -> AccountProfile {
    try await model.authorized { try await $0.profile() }
  }

  @Test func signsInWithTheNonceAndKeepsTheSession() async throws {
    let store = MemorySessionStore()
    let model = model(store)
    #expect(model.state == .guest)

    await model.signIn(with: .google)

    #expect(model.state == .signedIn(profile))
    #expect(model.signingIn == nil)
    #expect(model.signInFailure == nil)
    #expect(store.token == "new-token")
    #expect(google.nonces == ["nonce-1"])
    let exchange = try #require(
      try server.requests(exchangeMethod, as: Hawkr_Identity_V1alpha1_ExchangeIdTokenRequest.self)
        .first)
    #expect(exchange.provider == .google)
    #expect(exchange.idToken == "id-token")
    #expect(exchange.nonce == "nonce-1")
    #expect(server.bearer(exchangeMethod) == nil)
    #expect(server.bearer(sessionMethod) == "Bearer new-token")
    #expect(server.bearer(profileMethod) == "Bearer new-token")
  }

  @Test func showsNoErrorWhenTheUserCancels() async {
    google.result = .cancelled
    let store = MemorySessionStore()
    let model = model(store)

    await model.signIn(with: .google)

    #expect(model.state == .guest)
    #expect(model.signInFailure == nil)
    #expect(model.signingIn == nil)
    #expect(server.count(exchangeMethod) == 0)
  }

  @Test func reportsAProviderFailureAndAllowsAnotherTry() async {
    google.result = .failed
    let model = model(MemorySessionStore())

    await model.signIn(with: .google)
    #expect(model.state == .guest)
    #expect(model.signInFailure == .provider)
    google.result = .idToken("id-token")
    await model.signIn(with: .google)

    #expect(model.signInFailure == nil)
    #expect(model.state == .signedIn(profile))
  }

  @Test func reportsAnExpiredNonce() async {
    server.on(exchangeMethod, unauthenticated())
    let store = MemorySessionStore()
    let model = model(store)

    await model.signIn(with: .google)

    #expect(model.state == .guest)
    #expect(
      model.signInFailure == .request(message: commonError(.unauthenticated, .zhTw)))
    #expect(model.signingIn == nil)
    #expect(store.token == nil)
  }

  @Test(arguments: [nonceMethod, exchangeMethod])
  func doesNotResendAFailedSignInRequest(_ method: String) async {
    server.on(method, .failed("unavailable", status: 503))
    let model = model(MemorySessionStore())

    await model.signIn(with: .google)

    #expect(model.state == .guest)
    #expect(model.signInFailure != nil)
    #expect(server.count(method) == 1)
  }

  @Test func staysSignedOutAndRevokesWhenTheTokenCannotBeStored() async {
    let store = MemorySessionStore()
    store.fail("write")
    let model = model(store)

    await model.signIn(with: .google)

    #expect(model.state == .guest)
    #expect(model.signInFailure == .storage)
    #expect(model.signingIn == nil)
    #expect(server.bearer(signOutMethod) == "Bearer new-token")
    #expect(server.count(sessionMethod) == 0)
  }

  @Test func ignoresASecondPressWhileSigningIn() async {
    let gate = Gate()
    google.gate = gate
    let model = model(MemorySessionStore())

    let first = Task { await model.signIn(with: .google) }
    await gate.reached(1)
    #expect(model.signingIn == .google)
    await model.signIn(with: .google)
    gate.open(0)
    await first.value

    #expect(server.count(nonceMethod) == 1)
    #expect(google.nonces.count == 1)
  }

  @Test func doesNothingForAProviderWithoutConfiguration() async {
    let model = model(MemorySessionStore())

    #expect(model.isConfigured(.google))
    #expect(!model.isConfigured(.line))
    await model.signIn(with: .line)

    #expect(model.state == .guest)
    #expect(server.count(nonceMethod) == 0)
  }

  @Test func restoresTheStoredSession() async {
    let model = model(MemorySessionStore("old-token"))
    #expect(model.state == .restoring)

    await model.restore()

    #expect(model.state == .signedIn(profile))
    #expect(server.bearer(sessionMethod) == "Bearer old-token")
  }

  @Test func staysAGuestWithoutAStoredSession() async {
    let model = model(MemorySessionStore())

    await model.restore()

    #expect(model.state == .guest)
    #expect(server.count(sessionMethod) == 0)
  }

  @Test(arguments: [sessionMethod, profileMethod])
  func becomesAGuestAndForgetsTheTokenWhenUnauthenticated(_ method: String) async {
    server.on(method, unauthenticated())
    let store = MemorySessionStore("old-token")

    let model = await signedIn(store)

    #expect(model.state == .guest)
    #expect(store.token == nil)
  }

  @Test(arguments: [
    HTTPResponse.failed("unavailable", status: 503),
    HTTPResponse.failed("internal", status: 500),
    HTTPResponse.failed("deadline_exceeded", status: 504),
    HTTPResponse(
      code: .unavailable, headers: [:], message: nil, trailers: [:],
      error: URLError(.notConnectedToInternet), tracingInfo: nil),
  ])
  func keepsTheSessionWhenTheAccountCannotBeRead(_ failure: HTTPResponse) async {
    server.on(sessionMethod, failure)
    let store = MemorySessionStore("old-token")

    let model = await signedIn(store)
    #expect(model.state == .unavailable)
    #expect(store.token == "old-token")
    server.on(sessionMethod, sessionReply())
    await model.restore()

    #expect(model.state == .signedIn(profile))
  }

  @Test func isUnavailableWhenOnlyTheProfileFails() async {
    server.on(profileMethod, .failed())
    let store = MemorySessionStore("old-token")

    let model = await signedIn(store)

    #expect(model.state == .unavailable)
    #expect(store.token == "old-token")
  }

  @Test func keepsTheAccountWhenARefreshFails() async {
    let model = await signedIn(MemorySessionStore("old-token"))
    server.on(sessionMethod, .failed())

    await model.restore()

    #expect(model.state == .signedIn(profile))
  }

  @Test func showsTheSuspensionAndCanSignOut() async {
    var suspension = Hawkr_Identity_V1alpha1_Suspension()
    suspension.suspendedAt = Google_Protobuf_Timestamp(seconds: 1_000_000)
    suspension.category = .fraud
    suspension.reason = "操縱評價"
    server.on(sessionMethod, sessionReply(suspension))
    let store = MemorySessionStore("old-token")

    let model = await signedIn(store)

    #expect(
      model.state
        == .suspended(
          Suspension(
            suspendedAt: Date(timeIntervalSince1970: 1_000_000),
            category: Hawkr_Common_V1alpha1_PolicyCategory.fraud.uiText(.zhTw),
            reason: "操縱評價"),
          profile: profile))
    await model.signOut()
    #expect(model.state == .guest)
    #expect(store.token == nil)
  }

  @Test func showsASuspensionWithoutARecordOrProfile() async {
    var suspension = Hawkr_Identity_V1alpha1_Suspension()
    suspension.suspendedAt = Google_Protobuf_Timestamp(seconds: 1_000_000)
    server.on(sessionMethod, sessionReply(suspension))
    server.on(profileMethod, .failed())

    let model = await signedIn(MemorySessionStore("old-token"))

    #expect(
      model.state
        == .suspended(
          Suspension(
            suspendedAt: Date(timeIntervalSince1970: 1_000_000), category: nil, reason: nil),
          profile: nil))
  }

  @Test(arguments: [
    HTTPResponse.message(Hawkr_Identity_V1alpha1_SignOutResponse()),
    HTTPResponse.failed("unavailable", status: 503),
    unauthenticated(),
  ])
  func signsOutWhateverTheServerAnswers(_ reply: HTTPResponse) async {
    server.on(signOutMethod, reply)
    let store = MemorySessionStore("old-token")
    let model = await signedIn(store)

    await model.signOut()

    #expect(model.state == .guest)
    #expect(store.token == nil)
    #expect(!model.signOutFailed)
    #expect(server.bearer(signOutMethod) == "Bearer old-token")
    #expect(server.count(signOutMethod) == 1)
  }

  @Test func staysSignedInWhenTheTokenCannotBeDeleted() async {
    let store = MemorySessionStore("old-token")
    let model = await signedIn(store)
    store.fail("delete")

    await model.signOut()

    #expect(model.state == .signedIn(profile))
    #expect(model.signOutFailed)
    #expect(!model.isSigningOut)
    store.fail()
    await model.signOut()
    #expect(model.state == .guest)
    #expect(!model.signOutFailed)
  }

  @Test func sendsOneSignOutForTwoPresses() async {
    let model = await signedIn(MemorySessionStore("old-token"))
    server.hold(signOutMethod)

    let first = Task { await model.signOut() }
    await server.reached(signOutMethod, 1)
    #expect(model.isSigningOut)
    await model.signOut()
    server.release(signOutMethod, 0, .message(Hawkr_Identity_V1alpha1_SignOutResponse()))
    await first.value

    #expect(server.count(signOutMethod) == 1)
    #expect(model.state == .guest)
  }

  @Test(arguments: [sessionMethod, profileMethod])
  func discardsAReplyThatArrivesAfterSigningOut(_ method: String) async {
    server.hold(method)
    let model = model(MemorySessionStore("old-token"))

    let restore = Task { await model.restore() }
    await server.reached(method, 1)
    await model.signOut()
    server.release(method, 0, method == sessionMethod ? sessionReply() : profileReply())
    await restore.value

    #expect(model.state == .guest)
  }

  @Test func keepsTheNewAccountWhenAnOldReplyArrives() async {
    let store = MemorySessionStore("old-token")
    server.hold(profileMethod)
    let model = model(store)
    let restore = Task { await model.restore() }
    await server.reached(profileMethod, 1)
    await model.signOut()

    let signIn = Task { await model.signIn(with: .google) }
    await server.reached(profileMethod, 2)
    server.release(profileMethod, 1, profileReply("新帳號"))
    await signIn.value
    server.release(profileMethod, 0, profileReply("舊帳號"))
    await restore.value

    #expect(model.state == .signedIn(AccountProfile(displayName: "新帳號", avatar: nil)))
  }

  @Test func becomesAGuestWhenAnyAuthorizedRequestIsUnauthenticated() async {
    let store = MemorySessionStore("old-token")
    let model = await signedIn(store)
    server.on(profileMethod, unauthenticated())

    await #expect(throws: HawkrError.self) { try await profileCall(model) }

    #expect(model.state == .guest)
    #expect(store.token == nil)
  }

  @Test func keepsTheNewSessionWhenAnOldTokenIsRejected() async {
    let store = MemorySessionStore("old-token")
    let model = await signedIn(store)
    server.hold(profileMethod)
    let stale = Task { try await profileCall(model) }
    await server.reached(profileMethod, 2)
    await model.signOut()
    server.on(profileMethod, profileReply())
    await model.signIn(with: .google)

    server.release(profileMethod, 0, unauthenticated())
    _ = await stale.result

    #expect(model.state == .signedIn(profile))
    #expect(store.token == "new-token")
  }

  @Test func sendsNoBearerAfterSigningOut() async throws {
    let model = await signedIn(MemorySessionStore("old-token"))
    await model.signOut()

    await model.signIn(with: .google)

    #expect(server.bearer(nonceMethod) == nil)
  }

  @Test func readsTheSessionAgainOnResumeAfterTheKeychainWasLocked() async {
    let store = MemorySessionStore("old-token")
    store.fail("read")
    let model = model(store)
    #expect(model.state == .restoring)

    await model.restore()
    #expect(model.state == .unavailable)
    store.fail()
    await model.resume()

    #expect(model.state == .signedIn(profile))
    #expect(store.token == "old-token")
  }

  @Test func doesNotReadTheAccountAgainOnResumeWhenItIsShown() async {
    let model = await signedIn(MemorySessionStore("old-token"))

    await model.resume()

    #expect(server.count(sessionMethod) == 1)
  }

  @Test func reportsAFailedSignOutWhileTheKeychainIsUnreadable() async {
    let store = MemorySessionStore("old-token")
    store.fail("read", "delete")
    let model = await signedIn(store)

    await model.signOut()

    #expect(model.state == .unavailable)
    #expect(model.signOutFailed)
  }

  @Test func opensNoProviderAfterSignInIsCancelledBeforeTheNonce() async {
    server.hold(nonceMethod)
    let model = model(MemorySessionStore())
    let signIn = Task { await model.signIn(with: .google) }
    await server.reached(nonceMethod, 1)

    model.cancelSignIn()
    #expect(model.signingIn == nil)
    server.release(nonceMethod, 0, nonceReply())
    await signIn.value

    #expect(google.nonces.isEmpty)
    #expect(model.state == .guest)
    #expect(model.signInFailure == nil)
  }

  @Test func revokesTheSessionThatArrivesAfterSignInIsCancelled() async {
    server.hold(exchangeMethod)
    let store = MemorySessionStore()
    let model = model(store)
    let signIn = Task { await model.signIn(with: .google) }
    await server.reached(exchangeMethod, 1)

    model.cancelSignIn()
    server.release(exchangeMethod, 0, exchangeReply("new-token"))
    await signIn.value

    #expect(model.state == .guest)
    #expect(store.token == nil)
    #expect(server.count(signOutMethod) == 1)
    #expect(server.bearer(signOutMethod) == "Bearer new-token")
  }
}
