import Observation

@MainActor
@Observable
public final class AuthModel {
  public enum State: Equatable, Sendable {
    case guest
    case restoring
    case signedIn(AccountProfile)
    case suspended(Suspension, profile: AccountProfile?)
    case unavailable
  }

  public enum SignInFailure: Equatable, Sendable {
    case provider
    case storage
    case request(message: String?)
  }

  public private(set) var state: State
  public private(set) var signingIn: LoginProvider?
  public private(set) var signInFailure: SignInFailure?
  public private(set) var isSigningOut = false
  public private(set) var signOutFailed = false

  private let client: HawkrClient
  private let session: CurrentSession
  private let providers: [LoginProvider: any LoginProviderSDK]
  private var signInNumber = 0
  private var sessionNumber = 0
  private var loadNumber = 0

  public init(
    client: HawkrClient,
    session: CurrentSession,
    providers: [LoginProvider: any LoginProviderSDK] = [:]
  ) {
    self.client = client
    self.session = session
    self.providers = providers
    state = session.wasRead && session.token == nil ? .guest : .restoring
  }

  public func isConfigured(_ provider: LoginProvider) -> Bool {
    providers[provider] != nil
  }

  public func restore() async {
    do {
      try session.reload()
    } catch {
      state = .unavailable
      return
    }
    guard session.token != nil else {
      state = .guest
      return
    }
    await loadAccount()
  }

  public func resume() async {
    if state == .unavailable { await restore() }
  }

  public func cancelSignIn() {
    guard signingIn != nil else { return }
    signInNumber += 1
    signingIn = nil
  }

  public func signIn(with provider: LoginProvider) async {
    guard state == .guest, signingIn == nil, let sdk = providers[provider] else { return }
    signInNumber += 1
    let current = signInNumber
    signingIn = provider
    signInFailure = nil
    signOutFailed = false
    do {
      let nonce = try await client.loginNonce()
      guard current == signInNumber else { return }
      let result = await sdk.signIn(nonce: nonce)
      guard current == signInNumber else { return }
      switch result {
      case .cancelled:
        signingIn = nil
      case .failed:
        signInFailure = .provider
        signingIn = nil
      case .idToken(let idToken):
        let token = try await client.exchangeIDToken(idToken, provider: provider, nonce: nonce)
        guard current == signInNumber else {
          try? await client.signOut(token: token)
          return
        }
        await adopt(token)
      }
    } catch {
      guard current == signInNumber else { return }
      let failure = error as? HawkrError
      if failure?.kind != .canceled { signInFailure = .request(message: failure?.message) }
      signingIn = nil
    }
  }

  public func signOut() async {
    guard !isSigningOut, state != .guest else { return }
    try? session.reload()
    isSigningOut = true
    signOutFailed = false
    let current = sessionNumber
    if let token = session.token { try? await client.signOut(token: token) }
    isSigningOut = false
    guard current == sessionNumber else { return }
    do {
      try session.remove()
    } catch {
      signOutFailed = true
      return
    }
    becomeGuest()
  }

  public func authorized<Value: Sendable>(
    _ request: @Sendable (HawkrClient) async throws -> Value
  ) async throws -> Value {
    let current = sessionNumber
    do {
      return try await request(client)
    } catch let error as HawkrError where error.kind == .reauthenticate {
      if current == sessionNumber {
        session.discard()
        becomeGuest()
      }
      throw error
    }
  }

  private var hasAccount: Bool {
    switch state {
    case .signedIn, .suspended: true
    case .guest, .restoring, .unavailable: false
    }
  }

  private func adopt(_ token: String) async {
    do {
      try session.save(token)
    } catch {
      signInFailure = .storage
      signingIn = nil
      try? await client.signOut(token: token)
      return
    }
    sessionNumber += 1
    state = .restoring
    signingIn = nil
    await loadAccount()
  }

  private func becomeGuest() {
    sessionNumber += 1
    loadNumber += 1
    signOutFailed = false
    state = .guest
  }

  private func loadAccount() async {
    loadNumber += 1
    let current = loadNumber
    if !hasAccount { state = .restoring }
    do {
      let suspension = try await authorized { try await $0.accountSuspension() }
      guard current == loadNumber else { return }
      var profile: AccountProfile?
      do {
        profile = try await authorized { try await $0.profile() }
      } catch {
        if suspension == nil || (error as? HawkrError)?.kind == .reauthenticate { throw error }
      }
      guard current == loadNumber else { return }
      if let suspension {
        state = .suspended(suspension, profile: profile)
      } else if let profile {
        state = .signedIn(profile)
      }
    } catch {
      guard current == loadNumber, !Task.isCancelled, !hasAccount else { return }
      state = .unavailable
    }
  }
}
