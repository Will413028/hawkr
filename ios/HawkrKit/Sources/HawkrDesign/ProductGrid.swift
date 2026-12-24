import SwiftUI

enum ProductGridLayout {
  static func columnCount(for size: DynamicTypeSize) -> Int {
    size.isAccessibilitySize ? 1 : 2
  }
}

public struct ProductGrid<Item: Identifiable, Cell: View>: View {
  @Environment(\.dynamicTypeSize) private var typeSize

  private let items: [Item]
  private let cell: (Item) -> Cell

  public init(_ items: [Item], @ViewBuilder cell: @escaping (Item) -> Cell) {
    self.items = items
    self.cell = cell
  }

  public var body: some View {
    LazyVGrid(
      columns: Array(
        repeating: GridItem(.flexible(), spacing: DesignTokens.Spacing.space3, alignment: .top),
        count: ProductGridLayout.columnCount(for: typeSize)),
      spacing: DesignTokens.Spacing.space6
    ) {
      ForEach(items) { item in
        cell(item)
      }
    }
  }
}

private struct ProductGridSample: View {
  var body: some View {
    ScrollView {
      ProductGrid(ProductCardContent.samples) { content in
        ProductCard(content)
      }
      .padding()
    }
  }
}

#Preview("Product grid") {
  ProductGridSample()
}

#Preview("Product grid, AX5") {
  ProductGridSample()
    .environment(\.dynamicTypeSize, .accessibility5)
}
