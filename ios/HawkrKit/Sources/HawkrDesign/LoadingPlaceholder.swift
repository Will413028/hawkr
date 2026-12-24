import SwiftUI

public struct ProductGridPlaceholder: View {
  private struct Slot: Identifiable {
    let id: Int
  }

  private let label: LocalizedStringResource
  private let count: Int

  public init(_ label: LocalizedStringResource, count: Int = 4) {
    self.label = label
    self.count = count
  }

  public var body: some View {
    ProductGrid((0..<count).map(Slot.init)) { _ in
      VStack(alignment: .leading, spacing: DesignTokens.Spacing.space1) {
        ImageFill()
          .aspectRatio(4 / 3, contentMode: .fit)
          .clipShape(.rect(cornerRadius: DesignTokens.Radius.componentCard))
        Text(verbatim: "Placeholder title")
          .font(.cardTitle)
        Text(verbatim: "NT$0,000")
          .font(.cardPrice)
      }
      .frame(maxWidth: .infinity, alignment: .topLeading)
      .redacted(reason: .placeholder)
    }
    .accessibilityElement(children: .ignore)
    .accessibilityLabel(Text(label))
  }
}

private struct ProductGridPlaceholderSample: View {
  var body: some View {
    ScrollView {
      ProductGridPlaceholder("Loading")
        .padding()
    }
  }
}

#Preview("Loading placeholder") {
  ProductGridPlaceholderSample()
}

#Preview("Loading placeholder, AX5") {
  ProductGridPlaceholderSample()
    .environment(\.dynamicTypeSize, .accessibility5)
}
