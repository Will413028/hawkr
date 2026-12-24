import HawkrKit
import SwiftUI

public struct ProductRating: Hashable, Sendable {
  public let average: Double
  public let count: Int?
  public let accessibilityLabel: String

  public init(average: Double, count: Int?, accessibilityLabel: String) {
    self.average = average
    self.count = count
    self.accessibilityLabel = accessibilityLabel
  }

  var text: String {
    let score = average.formatted(.number.precision(.fractionLength(1)))
    guard let count else { return score }
    return "\(score) (\(count.formatted()))"
  }
}

public struct ProductCardContent: Identifiable, Hashable, Sendable {
  public let id: String
  public let title: String
  public let price: PriceDisplay
  public let originalPrice: PriceDisplay?
  public let rating: ProductRating?
  public let storeName: String?
  public let image: ImageTemplate?
  public let unavailableText: String?

  public init(
    id: String,
    title: String,
    price: PriceDisplay,
    originalPrice: PriceDisplay? = nil,
    rating: ProductRating? = nil,
    storeName: String? = nil,
    image: ImageTemplate? = nil,
    unavailableText: String? = nil
  ) {
    self.id = id
    self.title = title
    self.price = price
    self.originalPrice = originalPrice
    self.rating = rating
    self.storeName = storeName
    self.image = image
    self.unavailableText = unavailableText
  }
}

public struct ProductRatingText: View {
  private let rating: ProductRating

  public init(_ rating: ProductRating) {
    self.rating = rating
  }

  public var body: some View {
    HStack(spacing: DesignTokens.Spacing.space1) {
      Image(systemName: "star.fill")
        .foregroundStyle(Color.ratingStar)
      Text(verbatim: rating.text)
        .foregroundStyle(Color.secondaryText)
    }
    .font(.cardDetail)
    .accessibilityElement(children: .ignore)
    .accessibilityLabel(Text(verbatim: rating.accessibilityLabel))
  }
}

public struct ProductCard: View {
  @Environment(\.dynamicTypeSize) private var typeSize

  private let content: ProductCardContent

  public init(_ content: ProductCardContent) {
    self.content = content
  }

  public var body: some View {
    VStack(alignment: .leading, spacing: DesignTokens.Spacing.space1) {
      cover
      Text(verbatim: content.title)
        .font(.cardTitle)
        .foregroundStyle(Color.primary)
        .lineLimit(typeSize.isAccessibilitySize ? nil : 2)
        .multilineTextAlignment(.leading)
      ProductPriceText(content.price, originalPrice: content.originalPrice)
      if let rating = content.rating {
        ProductRatingText(rating)
      }
      if let storeName = content.storeName {
        Text(verbatim: storeName)
          .font(.cardDetail)
          .foregroundStyle(Color.secondaryText)
          .lineLimit(typeSize.isAccessibilitySize ? nil : 1)
      }
    }
    .frame(maxWidth: .infinity, alignment: .topLeading)
    .fixedSize(horizontal: false, vertical: true)
    .contentShape(.rect)
    .accessibilityElement(children: .combine)
  }

  private var cover: some View {
    Color.clear
      .aspectRatio(4 / 3, contentMode: .fit)
      .overlay {
        if let image = content.image {
          RemoteImage(image, preset: .card, contentMode: .fill) {
            ImageFill()
          } failure: {
            ImageFill(systemImage: "photo")
          }
        } else {
          ImageFill(systemImage: "photo")
        }
      }
      .opacity(content.unavailableText == nil ? 1 : 0.45)
      .overlay(alignment: .bottomLeading) {
        if let text = content.unavailableText {
          Text(verbatim: text)
            .font(.badge)
            .padding(.horizontal, DesignTokens.Spacing.space3)
            .padding(.vertical, DesignTokens.Spacing.space1)
            .background(.regularMaterial, in: .capsule)
            .padding(DesignTokens.Spacing.space2)
        }
      }
      .clipShape(.rect(cornerRadius: DesignTokens.Radius.componentCard))
  }
}

public struct ImageFill: View {
  private let systemImage: String?

  public init(systemImage: String? = nil) {
    self.systemImage = systemImage
  }

  public var body: some View {
    Rectangle()
      .fill(.fill.tertiary)
      .overlay {
        if let systemImage {
          Image(systemName: systemImage)
            .font(.title)
            .foregroundStyle(Color.secondaryText)
        }
      }
      .accessibilityHidden(true)
  }
}

extension ProductCardContent {
  static let samples = [
    ProductCardContent(
      id: "full",
      title: "Handmade ceramic mug with a long product name that wraps",
      price: PriceDisplay(text: "NT$1,280–1,580"),
      originalPrice: PriceDisplay(text: "NT$1,880", accessibilityLabel: "Was 1,880"),
      rating: ProductRating(average: 4.8, count: 126, accessibilityLabel: "Rated 4.8"),
      storeName: "Sample store"),
    ProductCardContent(
      id: "sold-out",
      title: "Linen tote bag",
      price: PriceDisplay(text: "NT$320"),
      unavailableText: "Sold out"),
  ]
}

private struct ProductCardSample: View {
  var body: some View {
    ScrollView {
      VStack(spacing: DesignTokens.Spacing.space6) {
        ForEach(ProductCardContent.samples) { content in
          ProductCard(content)
        }
      }
      .padding()
      .frame(maxWidth: 240)
    }
  }
}

#Preview("Product card") {
  ProductCardSample()
}

#Preview("Product card, AX5") {
  ProductCardSample()
    .environment(\.dynamicTypeSize, .accessibility5)
}
