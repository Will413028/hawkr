import HawkrDesign
import HawkrKit
import SwiftUI

struct StoreRow: View {
  let stores: HomeStores
  @ScaledMetric private var cardWidth: CGFloat = 132

  var body: some View {
    VStack(alignment: .leading, spacing: DesignTokens.Spacing.space3) {
      SectionHeader(title: stores.title, intro: stores.intro)
        .padding(.horizontal, DesignTokens.Spacing.space3)
      ScrollView(.horizontal) {
        HStack(alignment: .top, spacing: DesignTokens.Spacing.space3) {
          ForEach(stores.stores) { store in
            StoreCardView(store: store)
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
}

private struct StoreCardView: View {
  let store: StoreCard

  var body: some View {
    VStack(spacing: DesignTokens.Spacing.space2) {
      logo
      if let name = store.name {
        Text(verbatim: name)
          .font(.cardTitle.weight(.semibold))
          .multilineTextAlignment(.center)
      }
      if let rating = ProductRating(average: store.ratingAverage, count: store.reviewCount) {
        ProductRatingText(rating)
      }
      if let followers = store.followerCount {
        Text(.homeFollowers(followers))
          .font(.cardDetail)
          .foregroundStyle(Color.secondaryText)
          .multilineTextAlignment(.center)
      }
    }
    .padding(DesignTokens.Spacing.space3)
    .frame(maxWidth: .infinity)
    .background(.fill.quaternary, in: .rect(cornerRadius: DesignTokens.Radius.componentCard))
    .accessibilityElement(children: .combine)
  }

  private var logo: some View {
    Color.clear
      .frame(width: 64, height: 64)
      .overlay {
        if let image = store.logo {
          RemoteImage(image, preset: .avatar, contentMode: .fill) {
            ImageFill()
          } failure: {
            ImageFill(systemImage: "storefront")
          }
        } else {
          ImageFill(systemImage: "storefront")
        }
      }
      .clipShape(.circle)
  }
}
