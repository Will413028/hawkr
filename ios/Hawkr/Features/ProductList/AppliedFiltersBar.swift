import HawkrDesign
import HawkrKit
import SwiftUI

struct AppliedFiltersBar: View {
  let criteria: ProductCriteria
  let categoryNames: [String: String]
  let apply: (ProductCriteria) -> Void

  var body: some View {
    ScrollView(.horizontal) {
      HStack(spacing: DesignTokens.Spacing.space2) {
        ForEach(criteria.categoryIDs, id: \.self) { id in
          if let name = categoryNames[id] {
            chip(name) { $0.categoryIDs.removeAll { $0 == id } }
          }
        }
        if let price = criteria.minPrice {
          chip(String(localized: .filterPriceAtLeast(price.formatted))) { $0.minPrice = nil }
        }
        if let price = criteria.maxPrice {
          chip(String(localized: .filterPriceAtMost(price.formatted))) { $0.maxPrice = nil }
        }
        if criteria.onSaleOnly {
          chip(String(localized: .filterOnSale)) { $0.onSaleOnly = false }
        }
        Button {
          apply(ProductCriteria(sort: criteria.sort))
        } label: {
          Text(.listClearAll)
            .font(.subheadline)
            .frame(minWidth: 44, minHeight: 44)
            .contentShape(.rect)
        }
      }
    }
    .contentMargins(.horizontal, DesignTokens.Spacing.space3, for: .scrollContent)
    .scrollIndicators(.hidden)
    .fixedSize(horizontal: false, vertical: true)
  }

  private func chip(_ title: String, remove: @escaping (inout ProductCriteria) -> Void) -> some View
  {
    Button {
      var next = criteria
      remove(&next)
      apply(next)
    } label: {
      HStack(spacing: DesignTokens.Spacing.space2) {
        Text(verbatim: title)
        Image(systemName: "xmark")
          .font(.caption2.bold())
      }
      .font(.subheadline)
      .foregroundStyle(Color.primary)
      .padding(.horizontal, DesignTokens.Spacing.space3)
      .padding(.vertical, DesignTokens.Spacing.space2)
      .frame(minHeight: 44)
      .background(Color.brandSubtle, in: .capsule)
      .contentShape(.capsule)
    }
    .buttonStyle(.plain)
    .accessibilityLabel(Text(.listRemoveFilter(title)))
  }
}
