import HawkrDesign
import HawkrKit
import SwiftUI

struct CollectionRow: View {
  let collection: HomeCollection
  @ScaledMetric private var cardWidth: CGFloat = 156

  var body: some View {
    VStack(alignment: .leading, spacing: DesignTokens.Spacing.space3) {
      header
        .padding(.horizontal, DesignTokens.Spacing.space3)
      ScrollView(.horizontal) {
        HStack(alignment: .top, spacing: DesignTokens.Spacing.space3) {
          ForEach(collection.products) { product in
            ProductCard(ProductCardContent(product))
              .containerRelativeFrame(.horizontal) { width, _ in
                min(cardWidth, width * 0.85)
              }
          }
        }
      }
      .contentMargins(.horizontal, DesignTokens.Spacing.space3, for: .scrollContent)
      .scrollIndicators(.hidden)
    }
  }

  @ViewBuilder
  private var header: some View {
    if let id = collection.collectionID {
      NavigationLink(value: Route.collection(id: id, title: collection.title)) {
        SectionHeader(title: collection.title, intro: collection.intro, showsChevron: true)
          .frame(minHeight: 44)
          .contentShape(.rect)
      }
      .buttonStyle(.plain)
      .accessibilityHint(Text(.homeSeeAll))
    } else {
      SectionHeader(title: collection.title, intro: collection.intro)
    }
  }
}

struct SectionHeader: View {
  let title: String
  let intro: String
  var showsChevron = false

  var body: some View {
    VStack(alignment: .leading, spacing: DesignTokens.Spacing.space1) {
      HStack(spacing: DesignTokens.Spacing.space1) {
        Text(verbatim: title)
          .font(.title2.bold())
          .foregroundStyle(Color.primary)
          .multilineTextAlignment(.leading)
        if showsChevron {
          Image(systemName: "chevron.right")
            .font(.subheadline.bold())
            .foregroundStyle(Color.secondaryText)
            .accessibilityHidden(true)
        }
      }
      if !intro.isEmpty {
        Text(verbatim: intro)
          .font(.subheadline)
          .foregroundStyle(Color.secondaryText)
          .multilineTextAlignment(.leading)
      }
    }
    .accessibilityElement(children: .combine)
    .accessibilityAddTraits(.isHeader)
  }
}
