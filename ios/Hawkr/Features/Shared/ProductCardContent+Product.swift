import Foundation
import HawkrDesign
import HawkrKit

extension ProductCardContent {
  init(_ product: ProductSummary) {
    self.init(
      id: product.id,
      title: product.title,
      price: PriceDisplay(low: product.minPrice, high: product.maxPrice),
      originalPrice: product.compareAtMinPrice.map { low in
        let high = product.compareAtMaxPrice ?? low
        return PriceDisplay(
          low: low, high: high,
          accessibilityLabel: String(
            localized: .productOriginalPrice(Money.formattedRange(low, high))))
      },
      rating: ProductRating(average: product.ratingAverage, count: product.reviewCount),
      storeName: product.storeName,
      image: product.coverImage,
      unavailableText: product.unavailableText)
  }
}

extension ProductRating {
  init?(average: Double?, count: Int?) {
    guard let average, count != 0 else { return nil }
    let score = average.formatted(.number.precision(.fractionLength(1)))
    let label: LocalizedStringResource =
      if let count {
        .productRatingWithCount(score, count)
      } else {
        .productRating(score)
      }
    self.init(average: average, count: count, accessibilityLabel: String(localized: label))
  }
}
