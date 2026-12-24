import HawkrAPI
import SwiftUI
import Testing

@testable import HawkrDesign
@testable import HawkrKit

struct ProductCardTests {
  private func money(_ units: Int64) throws -> Money {
    var money = Google_Type_Money()
    money.currencyCode = "TWD"
    money.units = units
    return try Money(money)
  }

  @Test func showsThePriceRange() throws {
    let price = PriceDisplay(low: try money(1_280), high: try money(1_580))
    #expect(price.text == "NT$1,280–1,580")
    #expect(price.accessibilityLabel == nil)
  }

  @Test func showsOneAmountWhenTheRangeIsFlat() throws {
    let price = PriceDisplay(
      low: try money(320), high: try money(320), accessibilityLabel: "spoken")
    #expect(price.text == "NT$320")
    #expect(price.accessibilityLabel == "spoken")
  }

  @Test func showsTheRatingWithOneDecimalAndTheCount() {
    let rating = ProductRating(average: 4, count: 12, accessibilityLabel: "spoken")
    #expect(rating.text == "4.0 (12)")
  }

  @Test(arguments: [
    (DynamicTypeSize.large, 2), (.xxxLarge, 2), (.accessibility1, 1), (.accessibility5, 1),
  ])
  func usesOneColumnAtAccessibilitySizes(size: DynamicTypeSize, columns: Int) {
    #expect(ProductGridLayout.columnCount(for: size) == columns)
  }
}
