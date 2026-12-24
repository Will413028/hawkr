import Testing

@testable import HawkrKit

@MainActor
struct FirstSignInResultTests {
  @Test func keepsTheFirstReplyWhenTheSDKRepliesTwice() async {
    let result = await firstSignInResult { reply in
      reply(.cancelled)
      reply(.failed)
    }

    guard case .cancelled = result else {
      Issue.record("\(result)")
      return
    }
  }
}
