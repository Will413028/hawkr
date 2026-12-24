import HawkrDesign
import HawkrKit
import SwiftUI

struct ProductListView<NoResults: View>: View {
  private let model: ProductListModel
  private let failureMessage: LocalizedStringResource
  private let noResults: NoResults
  @State private var filter: FilterSession?
  @State private var categoryNames: [String: String]

  private struct FilterSession: Identifiable {
    let id = UUID()
    let model: FilterModel
  }

  init(
    model: ProductListModel, failureMessage: LocalizedStringResource,
    @ViewBuilder noResults: () -> NoResults
  ) {
    self.model = model
    self.failureMessage = failureMessage
    self.noResults = noResults()
    var names: [String: String] = [:]
    if case .category(let category) = model.source {
      names = Dictionary(
        category.children.map { ($0.id, $0.name) }, uniquingKeysWith: { first, _ in first })
    }
    _categoryNames = State(initialValue: names)
  }

  var body: some View {
    VStack(spacing: 0) {
      if isFiltered {
        AppliedFiltersBar(criteria: model.criteria, categoryNames: categoryNames, apply: apply)
      }
      content
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
    .toolbar {
      if model.source.isRefinable {
        ToolbarItemGroup(placement: .topBarTrailing) {
          sortMenu
          filterButton
        }
      }
    }
    .sheet(item: $filter) { session in
      FilterSheet(model: session.model) {
        for row in session.model.categoryRows {
          categoryNames[row.id] = row.name
        }
        Task {
          await session.model.apply()
        }
      }
    }
    .task {
      await model.loadIfNeeded()
    }
  }

  private var isFiltered: Bool {
    model.criteria != ProductCriteria(sort: model.criteria.sort)
  }

  private func apply(_ criteria: ProductCriteria) {
    Task {
      await model.apply(criteria)
    }
  }

  private var sortMenu: some View {
    Menu {
      Picker(
        selection: Binding(
          get: { model.criteria.sort },
          set: { sort in
            var criteria = model.criteria
            criteria.sort = sort
            apply(criteria)
          })
      ) {
        ForEach(model.source.availableSorts, id: \.self) { sort in
          if let text = sort.text(language: AppConfiguration.language) {
            Text(verbatim: text).tag(sort)
          }
        }
      } label: {
        Text(.listSort)
      }
    } label: {
      Label(.listSort, systemImage: "arrow.up.arrow.down")
    }
  }

  private var filterButton: some View {
    Button {
      filter = FilterSession(model: FilterModel(list: model))
    } label: {
      Label(
        isFiltered ? .listFilterActive : .listFilter,
        systemImage: isFiltered
          ? "line.3.horizontal.decrease.circle.fill" : "line.3.horizontal.decrease")
    }
  }

  @ViewBuilder
  private var content: some View {
    switch model.state {
    case .loading:
      ScrollView {
        ProductGridPlaceholder(.commonLoading)
          .padding(DesignTokens.Spacing.space3)
      }
    case .loaded(let content):
      grid(content)
    case .empty:
      if isFiltered {
        noMatches
      } else {
        noResults
      }
    case .failed:
      FailedStateView(
        .commonError, systemImage: "exclamationmark.triangle", message: failureMessage,
        retryTitle: .commonRetry
      ) {
        Task {
          await model.load()
        }
      }
    }
  }

  private var noMatches: some View {
    ContentUnavailableView {
      Label(.listNoMatch, systemImage: "line.3.horizontal.decrease")
    } description: {
      Text(.listNoMatchMessage)
        .foregroundStyle(Color.secondaryText)
    } actions: {
      Button(.listClearAllFilters) {
        apply(ProductCriteria(sort: model.criteria.sort))
      }
      .buttonStyle(.primary)
    }
  }

  private func grid(_ content: ProductListModel.Content) -> some View {
    ScrollView {
      LazyVStack(alignment: .leading, spacing: DesignTokens.Spacing.space3) {
        total(content.total)
          .font(.subheadline)
          .foregroundStyle(Color.secondaryText)
        ProductGrid(content.products) { product in
          ProductCard(ProductCardContent(product))
        }
        footer(content)
      }
      .padding(DesignTokens.Spacing.space3)
    }
  }

  private func total(_ total: ProductTotal) -> Text {
    switch total {
    case .exact(let count): Text(.listCount(count))
    case .moreThan(let count): Text(.listCountMoreThan(count))
    }
  }

  @ViewBuilder
  private func footer(_ content: ProductListModel.Content) -> some View {
    switch content.paging {
    case .more, .loading:
      ProgressView()
        .accessibilityLabel(Text(.commonLoading))
        .frame(maxWidth: .infinity, minHeight: 44)
        .onChange(of: content.paging, initial: true) { _, paging in
          if paging == .more {
            loadNextPage()
          }
        }
        .id(content.products.count)
    case .failed:
      VStack(spacing: DesignTokens.Spacing.space2) {
        Text(.listNextPageError)
          .foregroundStyle(Color.secondaryText)
        Button(.commonRetry, action: loadNextPage)
          .buttonStyle(.bordered)
          .controlSize(.large)
      }
      .frame(maxWidth: .infinity)
    case .end:
      Text(.listEnd)
        .font(.footnote)
        .foregroundStyle(Color.secondaryText)
        .frame(maxWidth: .infinity)
    }
  }

  private func loadNextPage() {
    Task {
      await model.loadNextPage()
    }
  }
}
