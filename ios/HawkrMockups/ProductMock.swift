import SwiftUI

enum ProductState: Hashable {
  case loaded, singleSKU, soldOut, discontinued, noReviews, loading, notFound, failed
}

struct ProductMock: View {
  let state: ProductState
  @State private var color = "燕麥白"
  @State private var size = "M"
  @State private var page: Int? = 0
  @State private var zoomed = false

  var body: some View {
    content
      .navigationBarTitleDisplayMode(.inline)
  }

  @ViewBuilder
  private var content: some View {
    switch state {
    case .loading: detail.redacted(reason: .placeholder).disabled(true)
    case .notFound:
      ContentUnavailableView(
        "找不到這個商品", systemImage: "bag.badge.questionmark",
        description: Text("商品可能已經移除，或連結有誤。"))
    case .failed: FailedView()
    default: detail
    }
  }

  private var product: MockProduct { MockData.products[state == .singleSKU ? 1 : 0] }

  private var unavailable: Bool {
    state == .soldOut || state == .discontinued || (color == "墨綠" && size == "XL")
  }

  private var detail: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 28) {
        gallery
        VStack(alignment: .leading, spacing: 28) {
          summary
          if state != .singleSKU && state != .discontinued {
            options
          }
          description
          hashtags
          store
          reviews
        }
        .padding(.horizontal, 16)
      }
      .padding(.bottom, 32)
    }
    .previewScroll()
    .fullScreenCover(isPresented: $zoomed) { ZoomedImage(product: product) }
  }

  private var gallery: some View {
    ScrollView(.horizontal) {
      LazyHStack(spacing: 0) {
        ForEach(0..<4, id: \.self) { index in
          Button {
            zoomed = true
          } label: {
            MockImage(symbol: product.symbol, hue: product.hue + Double(index) * 0.06)
          }
          .buttonStyle(.plain)
          .containerRelativeFrame(.horizontal)
          .accessibilityLabel("商品圖片，第 \(index + 1) 張，共 4 張")
          .accessibilityHint("放大")
        }
      }
      .scrollTargetLayout()
    }
    .scrollTargetBehavior(.paging)
    .scrollPosition(id: $page)
    .scrollIndicators(.hidden)
    .overlay(alignment: .bottomTrailing) {
      Text("\((page ?? 0) + 1) / 4")
        .font(.footnote.weight(.semibold).monospacedDigit())
        .padding(.horizontal, 12)
        .padding(.vertical, 6)
        .background(.regularMaterial, in: .capsule)
        .padding(12)
        .accessibilityHidden(true)
    }
  }

  private var summary: some View {
    VStack(alignment: .leading, spacing: 10) {
      PriceText(product: product, font: .title.bold())
      Text(product.title).font(.title3.weight(.semibold))
      ViewThatFits(in: .horizontal) {
        HStack(spacing: 12) { facts }
        VStack(alignment: .leading, spacing: 4) { facts }
      }
      .font(.subheadline)
      .foregroundStyle(Color.secondaryText)
      availability
    }
  }

  private var hashtags: some View {
    FlowLayout {
      ForEach(["#極簡", "#通勤"], id: \.self) { tag in
        NavigationLink(value: Route.list(.hashtag(tag), .loaded)) {
          Text(tag)
            .font(.subheadline)
            .foregroundStyle(Color.brand)
            .frame(minHeight: 44)
        }
      }
    }
  }

  @ViewBuilder
  private var facts: some View {
    if state == .noReviews {
      Text("尚無評價")
    } else {
      Label("4.8（126 則評價）", systemImage: "star.fill")
    }
    Text("已售出 1,024")
  }

  @ViewBuilder
  private var availability: some View {
    if state == .discontinued {
      notice("此商品已停售", symbol: "nosign")
    } else if unavailable {
      notice(state == .soldOut ? "已售完" : "這個規格已售完", symbol: "shippingbox")
    } else {
      Text("庫存 12 件")
        .font(.subheadline)
        .foregroundStyle(Color.secondaryText)
    }
  }

  private func notice(_ text: String, symbol: String) -> some View {
    Label(text, systemImage: symbol)
      .font(.subheadline.weight(.semibold))
      .padding(14)
      .frame(maxWidth: .infinity, alignment: .leading)
      .background(Color.brandSoft, in: .rect(cornerRadius: 14))
  }

  private var options: some View {
    VStack(alignment: .leading, spacing: 18) {
      axis("顏色", values: ["燕麥白", "墨綠", "炭灰"], selection: $color)
      axis("尺寸", values: ["S", "M", "L", "XL"], selection: $size)
    }
  }

  private func axis(_ name: String, values: [String], selection: Binding<String>) -> some View {
    VStack(alignment: .leading, spacing: 10) {
      HStack(spacing: 6) {
        Text(name).font(.headline)
        Text(selection.wrappedValue).foregroundStyle(Color.secondaryText)
      }
      FlowLayout {
        ForEach(values, id: \.self) { value in
          Chip(
            title: value, selected: selection.wrappedValue == value,
            disabled: state == .soldOut || (name == "尺寸" && value == "XL" && color == "墨綠")
          ) {
            selection.wrappedValue = value
          }
        }
      }
    }
  }

  private var description: some View {
    VStack(alignment: .leading, spacing: 14) {
      Text("商品說明").font(.title2.bold())
      Text("採用 240g 重磅純棉，經過預縮處理，洗後不易變形。版型略為寬鬆，單穿或內搭都合適。")
      VStack(alignment: .leading, spacing: 6) {
        ForEach(["領口加固不鬆垮", "雙針車縫下襬", "台灣製造"], id: \.self) { item in
          HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text("•")
            Text(item)
          }
        }
      }
      MockImage(symbol: "ruler", hue: 0.12, ratio: 16 / 9)
        .clipShape(.rect(cornerRadius: 14))
      sizeTable
    }
  }

  private var sizeTable: some View {
    ScrollView(.horizontal) {
      Grid(alignment: .leading, horizontalSpacing: 28, verticalSpacing: 12) {
        ForEach(
          [["尺寸", "肩寬", "胸寬", "衣長"], ["S", "44", "50", "66"], ["M", "46", "53", "69"]], id: \.self
        ) { row in
          GridRow {
            ForEach(row, id: \.self) { Text($0) }
          }
          Divider()
        }
      }
      .padding(.vertical, 4)
    }
    .scrollIndicators(.hidden)
  }

  private var store: some View {
    HStack(spacing: 12) {
      MockImage(symbol: "storefront", hue: 0.08, ratio: 1)
        .frame(width: 52)
        .clipShape(.circle)
      VStack(alignment: .leading, spacing: 3) {
        Text(product.store).font(.headline)
        Text("店家評分 4.7（892 則）")
          .font(.subheadline)
          .foregroundStyle(Color.secondaryText)
      }
      Spacer(minLength: 0)
    }
    .padding(16)
    .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 18))
    .accessibilityElement(children: .combine)
  }

  private var reviews: some View {
    VStack(alignment: .leading, spacing: 14) {
      Text("商品評價").font(.title2.bold())
      if state == .noReviews {
        Text("還沒有評價").foregroundStyle(Color.secondaryText)
      } else {
        ViewThatFits(in: .horizontal) {
          HStack(spacing: 24) { stats }
          VStack(alignment: .leading, spacing: 14) { stats }
        }
      }
    }
  }

  @ViewBuilder
  private var stats: some View {
    VStack(alignment: .leading, spacing: 2) {
      Text("4.8").font(.largeTitle.bold())
      Text("126 則評價")
        .font(.subheadline)
        .foregroundStyle(Color.secondaryText)
        .fixedSize()
    }
    VStack(spacing: 6) {
      ForEach([(5, 104), (4, 16), (3, 4), (2, 1), (1, 1)], id: \.0) { star, count in
        HStack(spacing: 8) {
          Text("\(star) 星").fixedSize()
          ProgressView(value: Double(count), total: 126).tint(Color.brand)
            .frame(minWidth: 60)
          Text("\(count)").monospacedDigit().frame(minWidth: 28, alignment: .trailing)
        }
        .font(.caption)
        .foregroundStyle(Color.secondaryText)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(star) 星，\(count) 則")
      }
    }
  }
}

private struct ZoomedImage: View {
  @Environment(\.dismiss) private var dismiss
  @State private var scale: CGFloat = 1
  let product: MockProduct

  var body: some View {
    NavigationStack {
      MockImage(symbol: product.symbol, hue: product.hue)
        .scaleEffect(scale)
        .gesture(MagnifyGesture().onChanged { scale = min(max($0.magnification, 1), 4) })
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(.black)
        .toolbar {
          ToolbarItem(placement: .cancellationAction) {
            Button("關閉", systemImage: "xmark") { dismiss() }
          }
        }
    }
  }
}
