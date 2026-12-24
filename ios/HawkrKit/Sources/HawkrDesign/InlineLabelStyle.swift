import SwiftUI

public struct InlineLabelStyle: LabelStyle {
  public func makeBody(configuration: Configuration) -> some View {
    HStack(alignment: .firstTextBaseline, spacing: DesignTokens.Spacing.space2) {
      configuration.icon
      configuration.title
    }
  }
}

extension LabelStyle where Self == InlineLabelStyle {
  public static var inline: InlineLabelStyle { InlineLabelStyle() }
}
