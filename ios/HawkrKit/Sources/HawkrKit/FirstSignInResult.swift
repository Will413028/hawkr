import Foundation

private final class FirstReply: @unchecked Sendable {
  private let lock = NSLock()
  private var continuation: CheckedContinuation<ProviderSignInResult, Never>?

  init(_ continuation: CheckedContinuation<ProviderSignInResult, Never>) {
    self.continuation = continuation
  }

  func send(_ result: ProviderSignInResult) {
    let waiting = lock.withLock {
      defer { continuation = nil }
      return continuation
    }
    waiting?.resume(returning: result)
  }
}

@MainActor
public func firstSignInResult(
  _ start: @MainActor (@escaping @Sendable (ProviderSignInResult) -> Void) -> Void
) async -> ProviderSignInResult {
  await withCheckedContinuation { continuation in
    let reply = FirstReply(continuation)
    start { reply.send($0) }
  }
}
