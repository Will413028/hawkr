import SwiftUI

enum StoreState: Hashable {
  case loaded, loading, empty, notFound, failed
}

struct StoreLabel: View {
  let name: String

  var body: some View {
    HStack(spacing: 12) {
      MockImage(symbol: "storefront", hue: 0.08, ratio: 1)
        .frame(width: 52)
        .clipShape(.circle)
      VStack(alignment: .leading, spacing: 3) {
        Text(name).font(.headline)
        Text("店家評分 4.7（892 則）")
          .font(.subheadline)
          .foregroundStyle(Color.secondaryText)
      }
    }
    .accessibilityElement(children: .combine)
  }
}

struct StoreMock: View {
  let state: StoreState
  @State private var query = ""
  @State private var sort = "最新上架"
  @State private var expanded = false

  var body: some View {
    content
      .navigationTitle(state == .loaded || state == .empty ? "日常織物" : "")
      .navigationBarTitleDisplayMode(.inline)
  }

  @ViewBuilder
  private var content: some View {
    switch state {
    case .loaded, .empty:
      page
        .searchable(
          text: $query, placement: .navigationBarDrawer(displayMode: .always), prompt: "搜尋這家店")
    case .loading: page.redacted(reason: .placeholder).disabled(true)
    case .notFound:
      ContentUnavailableView(
        "找不到這家店", systemImage: "storefront",
        description: Text("店家可能已經停止營業，或連結有誤。"))
    case .failed: FailedView()
    }
  }

  private var page: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 20) {
        StoreLabel(name: "日常織物")
        Text("1,204 位追蹤者")
          .font(.subheadline)
          .foregroundStyle(Color.secondaryText)
        VStack(alignment: .leading, spacing: 4) {
          Text("從布料開始挑選的日常衣著。每一批都先洗過、穿過，再決定要不要上架。我們和台灣的織廠合作，盡量做少量、耐穿、好搭配的款式。")
            .lineLimit(expanded ? nil : 2)
          Button(expanded ? "收合" : "看更多") { expanded.toggle() }
            .font(.subheadline.weight(.semibold))
            .frame(minHeight: 44)
        }
        if state == .empty {
          ContentUnavailableView("這家店還沒有商品", systemImage: "bag")
        } else {
          HStack {
            Text("48 件商品").foregroundStyle(Color.secondaryText)
            Spacer()
            Menu {
              Picker("排序", selection: $sort) {
                ForEach(["最新上架", "銷量最高", "價格低到高", "價格高到低", "評分最高"], id: \.self) {
                  Text($0)
                }
              }
            } label: {
              Label(sort, systemImage: "arrow.up.arrow.down")
            }
          }
          .font(.subheadline)
          ProductGrid(products: MockData.products)
        }
      }
      .padding(16)
    }
  }
}
