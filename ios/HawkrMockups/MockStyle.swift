import SwiftUI

extension Color {
  static func adaptive(light: UInt32, dark: UInt32) -> Color {
    Color(
      uiColor: UIColor { traits in
        let value = traits.userInterfaceStyle == .dark ? dark : light
        return UIColor(
          red: CGFloat(value >> 16 & 0xFF) / 255,
          green: CGFloat(value >> 8 & 0xFF) / 255,
          blue: CGFloat(value & 0xFF) / 255,
          alpha: 1)
      })
  }

  static let brand = adaptive(light: 0xB8441F, dark: 0xF2A541)
  static let onBrand = adaptive(light: 0xFFFFFF, dark: 0x191C18)
  static let brandSoft = adaptive(light: 0xFCEBE6, dark: 0x3A3226)
  static let secondaryText = adaptive(light: 0x5A6154, dark: 0xB4B9BE)
}

enum Phase: Hashable {
  case loaded, loading, empty, failed
}

struct BrandButtonStyle: ButtonStyle {
  @Environment(\.isEnabled) private var enabled

  func makeBody(configuration: Configuration) -> some View {
    configuration.label
      .font(.headline)
      .foregroundStyle(Color.onBrand)
      .padding(.horizontal, 24)
      .frame(minHeight: 50)
      .background(Color.brand, in: .capsule)
      .opacity(!enabled ? 0.4 : configuration.isPressed ? 0.7 : 1)
  }
}

struct FailedView: View {
  var title = "暫時無法載入"
  var message = "請確認網路連線後再試一次。"

  var body: some View {
    ContentUnavailableView {
      Label(title, systemImage: "wifi.exclamationmark")
    } description: {
      Text(message)
    } actions: {
      Button("重試") {}
        .buttonStyle(BrandButtonStyle())
    }
  }
}

struct MockImage: View {
  let symbol: String
  let hue: Double
  var ratio: CGFloat = 4 / 3

  var body: some View {
    Rectangle()
      .fill(
        LinearGradient(
          colors: [
            Color(hue: hue, saturation: 0.16, brightness: 0.95),
            Color(hue: hue, saturation: 0.34, brightness: 0.82),
          ], startPoint: .topLeading, endPoint: .bottomTrailing)
      )
      .aspectRatio(ratio, contentMode: .fit)
      .overlay {
        GeometryReader { proxy in
          Image(systemName: symbol)
            .font(.system(size: min(proxy.size.width, proxy.size.height) * 0.42, weight: .light))
            .foregroundStyle(Color(hue: hue, saturation: 0.6, brightness: 0.38))
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
      }
      .accessibilityHidden(true)
  }
}

struct PriceText: View {
  let product: MockProduct
  var font: Font = .headline

  var body: some View {
    ViewThatFits(in: .horizontal) {
      HStack(alignment: .firstTextBaseline, spacing: 6) { parts }
      VStack(alignment: .leading, spacing: 0) { parts }
    }
  }

  @ViewBuilder
  private var parts: some View {
    Text(product.price)
      .font(font)
      .foregroundStyle(Color.brand)
    if let original = product.original {
      Text(original)
        .font(.caption)
        .strikethrough()
        .foregroundStyle(Color.secondaryText)
        .accessibilityLabel("原價 \(original)")
    }
  }
}

struct ProductCard: View {
  let product: MockProduct

  var body: some View {
    VStack(alignment: .leading, spacing: 6) {
      MockImage(symbol: product.symbol, hue: product.hue)
        .opacity(product.soldOut ? 0.45 : 1)
        .overlay(alignment: .bottomLeading) {
          if product.soldOut {
            Text("已售完")
              .font(.caption.weight(.semibold))
              .padding(.horizontal, 10)
              .padding(.vertical, 5)
              .background(.regularMaterial, in: .capsule)
              .padding(8)
          }
        }
        .clipShape(.rect(cornerRadius: 14))
      Text(product.title)
        .font(.subheadline)
        .foregroundStyle(Color.primary)
        .lineLimit(2)
        .multilineTextAlignment(.leading)
      PriceText(product: product)
      if let rating = product.rating {
        HStack(spacing: 3) {
          Image(systemName: "star.fill")
            .foregroundStyle(Color(hue: 0.1, saturation: 0.75, brightness: 0.9))
          Text("\(rating)（\(product.reviews)）")
            .foregroundStyle(Color.secondaryText)
        }
        .font(.caption)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("評分 \(rating)，\(product.reviews) 則評價")
      }
      Text(product.store)
        .font(.caption)
        .foregroundStyle(Color.secondaryText)
        .lineLimit(1)
    }
    .frame(maxWidth: .infinity, alignment: .topLeading)
    .fixedSize(horizontal: false, vertical: true)
    .contentShape(.rect)
  }
}

struct ProductGrid: View {
  @Environment(\.dynamicTypeSize) private var typeSize
  let products: [MockProduct]

  var body: some View {
    LazyVGrid(
      columns: Array(
        repeating: GridItem(.flexible(), spacing: 14, alignment: .top),
        count: typeSize.isAccessibilitySize ? 1 : 2),
      spacing: 22
    ) {
      ForEach(products) { product in
        NavigationLink(value: Route.product(product.soldOut ? .soldOut : .loaded)) {
          ProductCard(product: product)
        }
        .buttonStyle(.plain)
      }
    }
  }
}

extension View {
  func previewScroll() -> some View {
    defaultScrollAnchor(UserDefaults.standard.bool(forKey: "bottom") ? .bottom : .top)
  }
}

struct Chip: View {
  let title: String
  var selected = false
  var disabled = false
  var action: () -> Void = {}

  var body: some View {
    Button(action: action) {
      Text(title)
        .font(.subheadline.weight(selected ? .semibold : .regular))
        .strikethrough(disabled)
        .foregroundStyle(
          selected ? Color.onBrand : disabled ? Color.secondaryText : Color.primary
        )
        .padding(.horizontal, 16)
        .frame(minHeight: 44)
        .background(selected ? Color.brand : Color(.secondarySystemFill), in: .capsule)
    }
    .buttonStyle(.plain)
    .accessibilityAddTraits(selected ? .isSelected : [])
  }
}

struct FlowLayout: Layout {
  var spacing: CGFloat = 8

  func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
    arrange(width: proposal.width ?? .infinity, subviews: subviews).size
  }

  func placeSubviews(
    in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()
  ) {
    let points = arrange(width: bounds.width, subviews: subviews).points
    for (subview, point) in zip(subviews, points) {
      subview.place(
        at: CGPoint(x: bounds.minX + point.x, y: bounds.minY + point.y),
        proposal: ProposedViewSize(width: bounds.width, height: nil))
    }
  }

  private func arrange(width: CGFloat, subviews: Subviews) -> (size: CGSize, points: [CGPoint]) {
    var points: [CGPoint] = []
    var x: CGFloat = 0
    var y: CGFloat = 0
    var row: CGFloat = 0
    var widest: CGFloat = 0
    for subview in subviews {
      let size = subview.sizeThatFits(ProposedViewSize(width: width, height: nil))
      if x > 0, x + size.width > width {
        x = 0
        y += row + spacing
        row = 0
      }
      points.append(CGPoint(x: x, y: y))
      widest = max(widest, x + size.width)
      x += size.width + spacing
      row = max(row, size.height)
    }
    return (CGSize(width: widest, height: y + row), points)
  }
}

struct BrandMark: View {
  var body: some View {
    Canvas { context, size in
      let scale = size.width / 120
      context.scaleBy(x: scale, y: scale)
      var awning = Path()
      awning.move(to: CGPoint(x: 28, y: 24))
      awning.addLine(to: CGPoint(x: 92, y: 24))
      awning.addLine(to: CGPoint(x: 102, y: 46))
      for center in [91.5, 70.5, 49.5, 28.5] {
        awning.addArc(
          center: CGPoint(x: center, y: 46), radius: 10.5, startAngle: .zero,
          endAngle: .degrees(180), clockwise: false)
      }
      awning.closeSubpath()
      var legs = Path()
      legs.move(to: CGPoint(x: 36, y: 67))
      legs.addLine(to: CGPoint(x: 36, y: 101))
      legs.move(to: CGPoint(x: 84, y: 67))
      legs.addLine(to: CGPoint(x: 84, y: 101))
      legs.move(to: CGPoint(x: 36, y: 83))
      legs.addLine(to: CGPoint(x: 84, y: 83))
      context.stroke(
        legs, with: .color(.adaptive(light: 0x1F2933, dark: 0xF5F7FA)),
        style: StrokeStyle(lineWidth: 14, lineCap: .round))
      context.clip(to: awning)
      context.fill(
        Path(CGRect(x: 0, y: 0, width: 120, height: 70)),
        with: .color(.adaptive(light: 0xE4572E, dark: 0xE4572E)))
      for x in [39.0, 81.0] {
        context.fill(
          Path(CGRect(x: x, y: 0, width: 21, height: 70)),
          with: .color(.adaptive(light: 0xF2A541, dark: 0xF2A541)))
      }
    }
    .aspectRatio(1, contentMode: .fit)
    .accessibilityHidden(true)
  }
}
