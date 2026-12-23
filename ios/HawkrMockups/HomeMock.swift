import SwiftUI

struct HomeMock: View {
  let phase: Phase
  var partial = false

  var body: some View {
    content
      .navigationTitle("首頁")
      .toolbar {
        ToolbarItem(placement: .principal) {
          HStack(spacing: 4) {
            BrandMark().frame(width: 30)
            Text("Hawkr").font(.headline)
          }
          .accessibilityElement(children: .combine)
        }
      }
      .navigationBarTitleDisplayMode(.inline)
  }

  @ViewBuilder
  private var content: some View {
    switch phase {
    case .loaded: feed
    case .loading: feed.redacted(reason: .placeholder).disabled(true)
    case .empty:
      ContentUnavailableView(
        "目前沒有推薦商品", systemImage: "bag", description: Text("可以先從分類或搜尋找商品。"))
    case .failed: FailedView()
    }
  }

  private var feed: some View {
    ScrollView {
      LazyVStack(alignment: .leading, spacing: 32) {
        BannerCarousel()
        ForEach(MockData.blocks) { block in
          BlockRow(block: block)
        }
        RecommendedStores()
        if partial {
          VStack(spacing: 10) {
            Text("部分內容暫時無法載入")
              .foregroundStyle(Color.secondaryText)
            Button("重新載入") {}
              .buttonStyle(.bordered)
          }
          .frame(maxWidth: .infinity)
        }
      }
      .padding(.vertical, 12)
    }
    .previewScroll()
    .refreshable {}
  }
}

private struct BannerCarousel: View {
  var body: some View {
    ScrollView(.horizontal) {
      HStack(spacing: 12) {
        banner("換季出清", button: "看商品", symbol: "tshirt", hue: 0.04)
        banner("週末露營提案", button: "", symbol: "tent", hue: 0.36)
      }
      .scrollTargetLayout()
    }
    .contentMargins(.horizontal, 16, for: .scrollContent)
    .scrollTargetBehavior(.viewAligned)
    .scrollIndicators(.hidden)
  }

  private func banner(_ title: String, button: String, symbol: String, hue: Double) -> some View {
    NavigationLink(value: Route.product(.loaded)) {
      MockImage(symbol: symbol, hue: hue, ratio: 16 / 9)
        .overlay(alignment: .bottomLeading) {
          VStack(alignment: .leading, spacing: 8) {
            Text(title).font(.title3.bold())
            if !button.isEmpty {
              Text(button)
                .font(.subheadline.weight(.semibold))
                .padding(.horizontal, 14)
                .padding(.vertical, 7)
                .background(.regularMaterial, in: .capsule)
            }
          }
          .foregroundStyle(.black)
          .padding(16)
          .environment(\.colorScheme, .light)
        }
        .clipShape(.rect(cornerRadius: 20))
    }
    .buttonStyle(.plain)
    .containerRelativeFrame(.horizontal)
  }
}

private struct RecommendedStores: View {
  var body: some View {
    VStack(alignment: .leading, spacing: 12) {
      Text("推薦店家").font(.title2.bold())
        .padding(.horizontal, 16)
      ScrollView(.horizontal) {
        HStack(alignment: .top, spacing: 12) {
          ForEach(["日常織物", "慢慢廚房", "山行裝備", "好好住"], id: \.self) { name in
            NavigationLink(value: Route.store(.loaded)) {
              StoreLabel(name: name)
                .padding(14)
                .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 18))
            }
            .buttonStyle(.plain)
          }
        }
      }
      .contentMargins(.horizontal, 16, for: .scrollContent)
      .scrollIndicators(.hidden)
    }
  }
}

private struct BlockRow: View {
  @ScaledMetric private var cardWidth: CGFloat = 156
  let block: MockBlock

  var body: some View {
    VStack(alignment: .leading, spacing: 12) {
      NavigationLink(value: Route.list(.collection(block.title), .loaded)) {
        VStack(alignment: .leading, spacing: 2) {
          HStack(spacing: 4) {
            Text(block.title).font(.title2.bold())
            Image(systemName: "chevron.right")
              .font(.subheadline.bold())
              .foregroundStyle(Color.secondaryText)
          }
          Text(block.intro)
            .font(.subheadline)
            .foregroundStyle(Color.secondaryText)
        }
      }
      .buttonStyle(.plain)
      .accessibilityHint("查看全部")
      .padding(.horizontal, 16)
      ScrollView(.horizontal) {
        HStack(alignment: .top, spacing: 14) {
          ForEach(block.products) { product in
            NavigationLink(value: Route.product(product.soldOut ? .soldOut : .loaded)) {
              ProductCard(product: product)
                .frame(width: min(cardWidth, 280))
            }
            .buttonStyle(.plain)
          }
        }
      }
      .contentMargins(.horizontal, 16, for: .scrollContent)
      .scrollIndicators(.hidden)
    }
  }
}
