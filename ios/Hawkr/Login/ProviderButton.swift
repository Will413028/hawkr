import GoogleSignIn
import HawkrKit
import LineSDK
import SwiftUI

struct ProviderButton: UIViewRepresentable {
  let provider: LoginProvider
  let action: () -> Void

  func makeCoordinator() -> Coordinator {
    Coordinator(action)
  }

  func makeUIView(context: Context) -> UIControl {
    let button = makeButton(context.coordinator)
    button.showsLargeContentViewer = true
    button.largeContentTitle = button.accessibilityLabel
    button.addInteraction(UILargeContentViewerInteraction())
    return button
  }

  func updateUIView(_ button: UIControl, context: Context) {
    context.coordinator.action = action
    button.isEnabled = context.environment.isEnabled
    button.accessibilityTraits = button.isEnabled ? .button : [.button, .notEnabled]
  }

  func sizeThatFits(
    _ proposal: ProposedViewSize, uiView: UIControl, context: Context
  ) -> CGSize? {
    let fitting =
      provider == .google ? uiView.sizeThatFits(.zero) : uiView.intrinsicContentSize
    return CGSize(width: max(proposal.width ?? 0, fitting.width), height: fitting.height)
  }

  private func makeButton(_ coordinator: Coordinator) -> UIControl {
    switch provider {
    case .google:
      let button = GIDSignInButton()
      button.style = .wide
      button.colorScheme = .light
      button.addTarget(coordinator, action: #selector(Coordinator.press), for: .touchUpInside)
      return button
    case .line:
      let button = LineButton()
      button.press = { [weak coordinator] in coordinator?.press() }
      button.titleLabel?.font = .boldSystemFont(ofSize: 14)
      button.buttonText = String(localized: .loginLine)
      button.accessibilityLabel = button.buttonText
      return button
    }
  }

  @MainActor
  final class Coordinator: NSObject {
    var action: () -> Void

    init(_ action: @escaping () -> Void) {
      self.action = action
    }

    @objc func press() {
      action()
    }
  }
}

private final class LineButton: LoginButton {
  var press: () -> Void = {}

  override func login() {
    press()
  }
}
