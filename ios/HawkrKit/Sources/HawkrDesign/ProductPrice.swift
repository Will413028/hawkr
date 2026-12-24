import HawkrKit
import SwiftUI

public struct PriceDisplay: Hashable, Sendable {
  public let text: String
  public let accessibilityLabel: String?

  public init(low: Money, high: Money, accessibilityLabel: String? = nil) {
    self.init(text: Money.formattedRange(low, high), accessibilityLabel: accessibilityLabel)
  }

  init(text: String, accessibilityLabel: String? = nil) {
    self.text = text
    self.accessibilityLabel = accessibilityLabel
  }
}

public struct ProductPriceText: View {
  private let price: PriceDisplay
  private let originalPrice: PriceDisplay?

  public init(_ price: PriceDisplay, originalPrice: PriceDisplay? = nil) {
    self.price = price
    self.originalPrice = originalPrice
  }

  public var body: some View {
    ViewThatFits(in: .horizontal) {
      HStack(alignment: .firstTextBaseline, spacing: DesignTokens.Spacing.space1) {
        amounts
      }
      VStack(alignment: .leading, spacing: 0) {
        amounts
      }
    }
  }

  @ViewBuilder
  private var amounts: some View {
    label(price)
      .font(.cardPrice)
      .foregroundStyle(Color.brand)
    if let originalPrice {
      label(originalPrice)
        .font(.cardOriginalPrice)
        .strikethrough()
        .foregroundStyle(Color.secondaryText)
    }
  }

  private func label(_ display: PriceDisplay) -> some View {
    Text(verbatim: display.text)
      .accessibilityElement(children: .ignore)
      .accessibilityLabel(Text(verbatim: display.accessibilityLabel ?? display.text))
  }
}

private struct ProductPriceSample: View {
  var body: some View {
    VStack(alignment: .leading, spacing: DesignTokens.Spacing.space3) {
      ProductPriceText(PriceDisplay(text: "NT$320"))
      ProductPriceText(
        PriceDisplay(text: "NT$1,280–1,580"),
        originalPrice: PriceDisplay(text: "NT$1,880–2,180", accessibilityLabel: "Was 1,880"))
    }
    .padding()
  }
}

#Preview("Price") {
  ProductPriceSample()
}

#Preview("Price, AX5") {
  ProductPriceSample()
    .environment(\.dynamicTypeSize, .accessibility5)
}
