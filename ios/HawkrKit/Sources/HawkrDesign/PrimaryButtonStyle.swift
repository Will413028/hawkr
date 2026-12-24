import SwiftUI

public struct PrimaryButtonStyle: ButtonStyle {
  @Environment(\.isEnabled) private var isEnabled

  public init() {}

  public func makeBody(configuration: Configuration) -> some View {
    configuration.label
      .font(.buttonLabel)
      .foregroundStyle(Color.onBrand)
      .multilineTextAlignment(.center)
      .padding(.horizontal, DesignTokens.Spacing.space6)
      .padding(.vertical, DesignTokens.Spacing.space3)
      .frame(minHeight: 50)
      .background(Color.brand, in: .capsule)
      .contentShape(.capsule)
      .opacity(!isEnabled ? 0.4 : configuration.isPressed ? 0.7 : 1)
  }
}

extension ButtonStyle where Self == PrimaryButtonStyle {
  public static var primary: PrimaryButtonStyle { PrimaryButtonStyle() }
}

private struct PrimaryButtonSample: View {
  var body: some View {
    VStack(spacing: DesignTokens.Spacing.space3) {
      Button("Continue") {}
      Button("Unavailable") {}
        .disabled(true)
    }
    .buttonStyle(.primary)
    .padding()
  }
}

#Preview("Primary button") {
  PrimaryButtonSample()
}

#Preview("Primary button, AX5") {
  PrimaryButtonSample()
    .environment(\.dynamicTypeSize, .accessibility5)
}
