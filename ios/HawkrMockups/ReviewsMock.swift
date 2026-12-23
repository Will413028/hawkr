import SwiftUI

enum ReviewsState: Hashable {
  case loaded, loading, empty, failed, reporting
}

struct MockReview: Identifiable {
  let id: Int
  let author: String?
  let rating: Int
  let date: String
  let sku: String
  let text: String
  var images = 0
  var reply: String?

  static let all = [
    MockReview(
      id: 1, author: "小滿", rating: 5, date: "2026年12月18日", sku: "燕麥白／M",
      text: "布料厚實但不悶，洗了三次領口還是很挺。", images: 2, reply: "謝謝你的回饋，墨綠色下週補貨。"),
    MockReview(
      id: 2, author: nil, rating: 4, date: "2026年12月15日", sku: "炭灰／L",
      text: "版型比想像中寬一點，建議買小一號。"),
    MockReview(
      id: 3, author: "阿哲", rating: 5, date: "2026年12月9日", sku: "墨綠／M", text: "顏色和照片一致，出貨很快。"),
    MockReview(
      id: 4, author: "Mina", rating: 3, date: "2026年12月2日", sku: "燕麥白／S",
      text: "質感不錯，但衣長對我來說偏短。"),
  ]
}

struct Stars: View {
  let rating: Int

  var body: some View {
    HStack(spacing: 2) {
      ForEach(1...5, id: \.self) { star in
        Image(systemName: star <= rating ? "star.fill" : "star")
      }
    }
    .font(.caption)
    .foregroundStyle(Color(hue: 0.1, saturation: 0.75, brightness: 0.9))
    .accessibilityElement(children: .ignore)
    .accessibilityLabel("\(rating) 顆星")
  }
}

struct RatingSummary: View {
  var selected: Int?
  var select: ((Int) -> Void)?

  var body: some View {
    ViewThatFits(in: .horizontal) {
      HStack(spacing: 24) { parts }
      VStack(alignment: .leading, spacing: 14) { parts }
    }
  }

  @ViewBuilder
  private var parts: some View {
    VStack(alignment: .leading, spacing: 2) {
      Text("4.8").font(.largeTitle.bold())
      Text("126 則評價")
        .font(.subheadline)
        .foregroundStyle(Color.secondaryText)
        .fixedSize()
    }
    VStack(spacing: select == nil ? 6 : 0) {
      ForEach([(5, 104), (4, 16), (3, 4), (2, 1), (1, 1)], id: \.0) { star, count in
        if let select {
          Button {
            select(star)
          } label: {
            bar(star, count: count).frame(minHeight: 44).contentShape(.rect)
          }
          .buttonStyle(.plain)
          .accessibilityHint("只看這個星等")
          .accessibilityAddTraits(selected == star ? .isSelected : [])
        } else {
          bar(star, count: count)
        }
      }
    }
  }

  private func bar(_ star: Int, count: Int) -> some View {
    HStack(spacing: 8) {
      Text("\(star) 星").fixedSize()
        .fontWeight(selected == star ? .bold : .regular)
      ProgressView(value: Double(count), total: 126).tint(Color.brand)
        .frame(minWidth: 60)
      Text("\(count)").monospacedDigit().frame(minWidth: 28, alignment: .trailing)
    }
    .font(.caption)
    .foregroundStyle(selected == star ? Color.primary : Color.secondaryText)
    .accessibilityElement(children: .ignore)
    .accessibilityLabel("\(star) 星，\(count) 則")
  }
}

struct ReviewRow: View {
  let review: MockReview
  var report: (() -> Void)?

  var body: some View {
    VStack(alignment: .leading, spacing: 8) {
      HStack(alignment: .top) {
        VStack(alignment: .leading, spacing: 4) {
          Text(review.author ?? "匿名會員").font(.subheadline.weight(.semibold))
          Stars(rating: review.rating)
        }
        Spacer()
        if let report {
          Menu {
            Button("檢舉這則評價", systemImage: "flag", action: report)
          } label: {
            Label("更多", systemImage: "ellipsis")
              .labelStyle(.iconOnly)
              .foregroundStyle(Color.secondaryText)
              .frame(width: 44, height: 44)
          }
        }
      }
      Text("\(review.date)　\(review.sku)")
        .font(.caption)
        .foregroundStyle(Color.secondaryText)
      Text(review.text)
      if review.images > 0 {
        HStack(spacing: 8) {
          ForEach(0..<review.images, id: \.self) { index in
            MockImage(symbol: "tshirt", hue: 0.1 + Double(index) * 0.2, ratio: 1)
              .frame(width: 72)
              .clipShape(.rect(cornerRadius: 10))
          }
        }
      }
      if let reply = review.reply {
        VStack(alignment: .leading, spacing: 4) {
          Text("店家回覆").font(.caption.weight(.semibold))
          Text(reply).font(.subheadline)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 12))
      }
    }
    .frame(maxWidth: .infinity, alignment: .leading)
  }
}

struct ReviewsMock: View {
  let state: ReviewsState
  @State private var rating: Int?
  @State private var withImages = false
  @State private var reporting: Bool

  init(state: ReviewsState) {
    self.state = state
    _rating = State(initialValue: state == .empty ? 2 : nil)
    _withImages = State(initialValue: state == .empty)
    _reporting = State(initialValue: state == .reporting)
  }

  private var reviews: [MockReview] {
    MockReview.all.filter {
      (rating == nil || $0.rating == rating) && (!withImages || $0.images > 0)
    }
  }

  var body: some View {
    content
      .navigationTitle("商品評價")
      .navigationBarTitleDisplayMode(.inline)
      .sheet(isPresented: $reporting) { ReportMock() }
  }

  @ViewBuilder
  private var content: some View {
    switch state {
    case .failed: FailedView()
    case .loading: list.redacted(reason: .placeholder).disabled(true)
    default: list
    }
  }

  private var list: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 18) {
        RatingSummary(selected: rating) { star in
          rating = rating == star ? nil : star
        }
        FlowLayout {
          Chip(title: "全部", selected: rating == nil && !withImages) {
            rating = nil
            withImages = false
          }
          if let rating {
            Chip(title: "\(rating) 星", selected: true) { self.rating = nil }
          }
          Chip(title: "有圖片", selected: withImages) { withImages.toggle() }
        }
        if reviews.isEmpty {
          ContentUnavailableView("沒有符合條件的評價", systemImage: "text.bubble")
        }
        ForEach(reviews) { review in
          ReviewRow(review: review) { reporting = true }
          Divider()
        }
      }
      .padding(16)
    }
  }
}

private struct ReportMock: View {
  @Environment(\.dismiss) private var dismiss
  @State private var reason: String?

  var body: some View {
    NavigationStack {
      Form {
        Section("為什麼要檢舉？") {
          ForEach(
            ["垃圾訊息", "騷擾或霸凌", "仇恨或歧視言論", "色情或性相關內容", "不實或誤導資訊", "食品安全", "詐欺或操縱交易", "其他"],
            id: \.self
          ) { name in
            Button {
              reason = name
            } label: {
              HStack {
                Text(name).foregroundStyle(Color.primary)
                Spacer()
                if reason == name {
                  Image(systemName: "checkmark").foregroundStyle(Color.brand)
                }
              }
            }
            .accessibilityAddTraits(reason == name ? .isSelected : [])
          }
        }
      }
      .navigationTitle("檢舉評價")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("取消", systemImage: "xmark") { dismiss() }
        }
      }
      .safeAreaInset(edge: .bottom) {
        Button {
          dismiss()
        } label: {
          Text("送出檢舉").frame(maxWidth: .infinity)
        }
        .buttonStyle(BrandButtonStyle())
        .disabled(reason == nil)
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
        .background(.bar)
      }
    }
  }
}
