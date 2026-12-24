import HawkrDesign
import HawkrKit
import SwiftUI

struct CategoriesView: View {
  let model: CategoriesModel
  let client: HawkrClient

  var body: some View {
    NavigationStack {
      content
        .navigationTitle(.categoriesTitle)
        .routeDestinations(client: client)
    }
    .task {
      if model.state == .loading {
        await model.load()
      }
    }
  }

  @ViewBuilder
  private var content: some View {
    switch model.state {
    case .loading:
      List(0..<6, id: \.self) { _ in
        VStack(alignment: .leading, spacing: DesignTokens.Spacing.space1) {
          Text(verbatim: "Placeholder")
            .font(.headline)
          Text(verbatim: "Placeholder subcategories")
            .font(.subheadline)
        }
        .redacted(reason: .placeholder)
      }
      .listStyle(.plain)
      .accessibilityElement(children: .ignore)
      .accessibilityLabel(Text(.commonLoading))
    case .loaded(let categories):
      List(categories) { category in
        NavigationLink(value: Route.category(category)) {
          CategoryLabel(category: category)
        }
      }
      .listStyle(.plain)
    case .empty:
      ScrollView {
        EmptyStateView(.categoriesEmpty, systemImage: "square.grid.2x2")
      }
      .defaultScrollAnchor(.center, for: .alignment)
      .refreshable {
        await model.load()
      }
    case .failed:
      FailedStateView(
        .commonError, systemImage: "exclamationmark.triangle", message: .commonErrorMessage,
        retryTitle: .commonRetry
      ) {
        Task {
          await model.load()
        }
      }
    }
  }
}

private struct CategoryLabel: View {
  let category: ProductCategory
  @Environment(\.dynamicTypeSize) private var typeSize

  var body: some View {
    VStack(alignment: .leading, spacing: DesignTokens.Spacing.space1) {
      Text(verbatim: category.name)
        .font(.headline)
      if !category.children.isEmpty {
        Text(
          verbatim: category.children.map(\.name)
            .joined(separator: String(localized: .categoriesSeparator))
        )
        .font(.subheadline)
        .foregroundStyle(Color.secondaryText)
        .lineLimit(typeSize.isAccessibilitySize ? nil : 1)
      }
    }
    .padding(.vertical, DesignTokens.Spacing.space1)
    .frame(minHeight: 44, alignment: .leading)
  }
}
