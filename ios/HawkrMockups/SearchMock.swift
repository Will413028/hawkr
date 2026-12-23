import SwiftUI

enum SearchState: Hashable {
  case idle, idleWithoutTrending, suggesting, results, loading, empty, failed

  var query: String {
    switch self {
    case .idle, .idleWithoutTrending: ""
    case .suggesting, .results, .loading, .failed: "耳機"
    case .empty: "量子腳踏車"
    }
  }
}

struct SearchMock: View {
  @State private var state: SearchState
  @State private var query: String
  @State private var recent = MockData.recent
  @State private var sort = "推薦"
  @State private var filtering = false
  @State private var filters = Filters()

  init(state: SearchState) {
    _state = State(initialValue: state)
    _query = State(initialValue: state.query)
  }

  var body: some View {
    content
      .navigationTitle("搜尋")
      .navigationBarTitleDisplayMode(.inline)
      .searchable(
        text: $query, placement: .navigationBarDrawer(displayMode: .always), prompt: "搜尋商品"
      )
      .onSubmit(of: .search) { state = .results }
      .onChange(of: query) { _, text in
        if text.isEmpty {
          state = .idle
        } else if state == .idle || state == .idleWithoutTrending {
          state = .suggesting
        }
      }
      .toolbar {
        if state == .results || state == .loading {
          RefineToolbar(
            sorts: ["推薦", "最新上架", "銷量最高", "價格低到高", "價格高到低", "評分最高"],
            sort: $sort, filtering: $filtering, filtered: filters.isActive)
        }
      }
      .safeAreaInset(edge: .top, spacing: 0) {
        if state == .results {
          AppliedFilters(filters: $filters)
        }
      }
      .sheet(isPresented: $filtering) {
        FilterSheet(filters: $filters, options: MockData.categories.map(\.name))
      }
  }

  @ViewBuilder
  private var content: some View {
    switch state {
    case .idle, .idleWithoutTrending: start
    case .suggesting: suggestions
    case .results: results
    case .loading: results.redacted(reason: .placeholder).disabled(true)
    case .empty:
      noResults
    case .failed: FailedView(message: "搜尋文字已保留，請確認網路連線後再試一次。")
    }
  }

  private var start: some View {
    List {
      if !recent.isEmpty {
        Section {
          ForEach(recent, id: \.self) { text in
            Button {
              query = text
              state = .results
            } label: {
              Label(text, systemImage: "clock").foregroundStyle(Color.primary)
            }
          }
          .onDelete { recent.remove(atOffsets: $0) }
        } header: {
          HStack {
            Text("最近搜尋")
            Spacer()
            Button("清除") { recent = [] }.font(.subheadline)
          }
        }
      }
      if state != .idleWithoutTrending {
        trending
      }
    }
    .listStyle(.plain)
  }

  private var noResults: some View {
    List {
      VStack(alignment: .leading, spacing: 6) {
        Text("找不到「\(query)」的商品").font(.title3.bold())
        Text("檢查有沒有錯字，或從下面找找看。")
          .foregroundStyle(Color.secondaryText)
      }
      .listRowSeparator(.hidden)
      trending
      Section("分類") {
        ForEach(MockData.categories) { category in
          NavigationLink(category.name, value: Route.list(.category(category), .loaded))
        }
      }
    }
    .listStyle(.plain)
  }

  private var trending: some View {
    Section("熱門標籤") {
      FlowLayout {
        ForEach(MockData.trending, id: \.self) { tag in
          NavigationLink(value: Route.list(.hashtag(tag), .loaded)) {
            Text(tag)
              .font(.subheadline)
              .padding(.horizontal, 16)
              .frame(minHeight: 44)
              .background(Color(.secondarySystemFill), in: .capsule)
          }
          .buttonStyle(.plain)
          .navigationLinkIndicatorVisibility(.hidden)
        }
      }
      .listRowSeparator(.hidden)
    }
  }

  private var suggestions: some View {
    List(MockData.suggestions, id: \.self) { text in
      Button {
        query = text
        state = .results
      } label: {
        Label(text, systemImage: "magnifyingglass").foregroundStyle(Color.primary)
      }
    }
    .listStyle(.plain)
  }

  private var results: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 14) {
        Text("超過 1,000 件商品")
          .font(.subheadline)
          .foregroundStyle(Color.secondaryText)
        ProductGrid(products: MockData.rotated(1))
      }
      .padding(16)
    }
  }
}
