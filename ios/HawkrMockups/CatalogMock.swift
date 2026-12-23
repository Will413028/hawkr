import SwiftUI

enum ListSource: Hashable {
  case category(MockCategory)
  case collection(String)
  case hashtag(String)

  var title: String {
    switch self {
    case .category(let category): category.name
    case .collection(let title): title
    case .hashtag(let name): name
    }
  }

  var children: [String] {
    if case .category(let category) = self { return category.children }
    return []
  }

  var canRefine: Bool {
    if case .collection = self { return false }
    return true
  }
}

struct CategoriesMock: View {
  let phase: Phase

  var body: some View {
    content.navigationTitle("分類")
  }

  @ViewBuilder
  private var content: some View {
    switch phase {
    case .loaded: list
    case .loading: list.redacted(reason: .placeholder).disabled(true)
    case .empty: ContentUnavailableView("目前沒有分類", systemImage: "square.grid.2x2")
    case .failed: FailedView()
    }
  }

  private var list: some View {
    List(MockData.categories) { category in
      NavigationLink(value: Route.list(.category(category), .loaded)) {
        VStack(alignment: .leading, spacing: 3) {
          Text(category.name).font(.headline)
          Text(category.children.joined(separator: "、"))
            .font(.subheadline)
            .foregroundStyle(Color.secondaryText)
            .lineLimit(1)
        }
        .padding(.vertical, 4)
      }
    }
    .listStyle(.plain)
  }
}

struct Filters: Equatable {
  var categories: Set<String> = []
  var minimum = ""
  var maximum = ""
  var onSale = false

  var isActive: Bool { self != Filters() }
}

struct AppliedFilters: View {
  @Binding var filters: Filters

  var body: some View {
    if filters.isActive {
      ScrollView(.horizontal) {
        HStack(spacing: 8) {
          ForEach(filters.categories.sorted(), id: \.self) { name in
            tag(name) { filters.categories.remove(name) }
          }
          if !filters.minimum.isEmpty {
            tag("NT$\(filters.minimum) 以上") { filters.minimum = "" }
          }
          if !filters.maximum.isEmpty {
            tag("NT$\(filters.maximum) 以下") { filters.maximum = "" }
          }
          if filters.onSale {
            tag("特價") { filters.onSale = false }
          }
          Button("清除全部") { filters = Filters() }
            .font(.subheadline)
            .frame(minHeight: 44)
        }
      }
      .contentMargins(.horizontal, 16, for: .scrollContent)
      .scrollIndicators(.hidden)
    }
  }

  private func tag(_ title: String, remove: @escaping () -> Void) -> some View {
    Button(action: remove) {
      HStack(spacing: 6) {
        Text(title)
        Image(systemName: "xmark").font(.caption2.bold())
      }
      .font(.subheadline)
      .foregroundStyle(Color.primary)
      .padding(.horizontal, 12)
      .frame(minHeight: 36)
      .background(Color.brandSoft, in: .capsule)
      .frame(minHeight: 44)
    }
    .buttonStyle(.plain)
    .accessibilityLabel("移除條件：\(title)")
  }
}

struct ProductListMock: View {
  let source: ListSource
  let phase: Phase
  @State private var sort = "最新上架"
  @State private var filtering: Bool
  @State private var filters: Filters

  init(source: ListSource, phase: Phase, filtering: Bool = false, filters: Filters = Filters()) {
    self.source = source
    self.phase = phase
    _filtering = State(initialValue: filtering)
    _filters = State(
      initialValue: phase == .empty ? Filters(maximum: "50", onSale: true) : filters)
  }

  var body: some View {
    content
      .navigationTitle(source.title)
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        if source.canRefine {
          RefineToolbar(
            sorts: ["最新上架", "銷量最高", "價格低到高", "價格高到低", "評分最高"], sort: $sort,
            filtering: $filtering, filtered: filters.isActive)
        }
      }
      .sheet(isPresented: $filtering) {
        FilterSheet(filters: $filters, options: source.children)
      }
      .safeAreaInset(edge: .top, spacing: 0) {
        if source.canRefine {
          AppliedFilters(filters: $filters)
        }
      }
  }

  @ViewBuilder
  private var content: some View {
    switch phase {
    case .loaded: grid
    case .loading: grid.redacted(reason: .placeholder).disabled(true)
    case .empty:
      if filters.isActive {
        NoMatchView { filters = Filters() }
      } else {
        ContentUnavailableView("這裡還沒有商品", systemImage: "bag")
      }
    case .failed: FailedView()
    }
  }

  private var grid: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 14) {
        Text(filters.isActive ? "42 件商品" : "386 件商品")
          .font(.subheadline)
          .foregroundStyle(Color.secondaryText)
        ProductGrid(products: MockData.products)
        Text("已顯示全部商品")
          .font(.footnote)
          .foregroundStyle(Color.secondaryText)
          .frame(maxWidth: .infinity)
      }
      .padding(16)
    }
  }
}

struct NoMatchView: View {
  let clear: () -> Void

  var body: some View {
    ContentUnavailableView {
      Label("沒有符合條件的商品", systemImage: "line.3.horizontal.decrease")
    } description: {
      Text("移除上方的條件再試一次。")
    } actions: {
      Button("清除全部條件", action: clear)
        .buttonStyle(BrandButtonStyle())
    }
  }
}

struct RefineToolbar: ToolbarContent {
  let sorts: [String]
  @Binding var sort: String
  @Binding var filtering: Bool
  let filtered: Bool

  var body: some ToolbarContent {
    ToolbarItemGroup(placement: .topBarTrailing) {
      Menu {
        Picker("排序", selection: $sort) {
          ForEach(sorts, id: \.self) { Text($0) }
        }
      } label: {
        Label("排序", systemImage: "arrow.up.arrow.down")
      }
      Button {
        filtering = true
      } label: {
        Label(
          filtered ? "篩選，已套用" : "篩選",
          systemImage: filtered
            ? "line.3.horizontal.decrease.circle.fill" : "line.3.horizontal.decrease")
      }
    }
  }
}

struct FilterSheet: View {
  @Environment(\.dismiss) private var dismiss
  @Binding var filters: Filters
  let options: [String]
  @State private var draft: Filters

  init(filters: Binding<Filters>, options: [String]) {
    _filters = filters
    self.options = options
    _draft = State(initialValue: filters.wrappedValue)
  }

  private var invalid: Bool {
    guard let low = Int(draft.minimum), let high = Int(draft.maximum) else { return false }
    return high < low
  }

  var body: some View {
    NavigationStack {
      Form {
        Section {
          Toggle(isOn: $draft.onSale) {
            HStack {
              Text("只看特價")
              Text("23").foregroundStyle(Color.secondaryText)
            }
          }
          .tint(Color.brand)
        }
        Section {
          price("最低價", text: $draft.minimum)
          price("最高價", text: $draft.maximum)
        } header: {
          Text("價格（NT$）")
        } footer: {
          if invalid {
            Text("最高價不可低於最低價").foregroundStyle(.red)
          } else {
            Text("這些商品的價格從 190 到 3,980")
          }
        }
        if !options.isEmpty {
          Section("分類") {
            ForEach(Array(options.enumerated()), id: \.element) { index, name in
              option(name, count: 96 - index * 9)
            }
          }
        }
      }
      .navigationTitle("篩選")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("取消", systemImage: "xmark") { dismiss() }
        }
        ToolbarItem(placement: .topBarTrailing) {
          Button("清除") { draft = Filters() }
            .disabled(!draft.isActive)
        }
      }
      .safeAreaInset(edge: .bottom) {
        Button {
          filters = draft
          dismiss()
        } label: {
          Text("套用").frame(maxWidth: .infinity)
        }
        .buttonStyle(BrandButtonStyle())
        .disabled(invalid)
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
        .background(.bar)
      }
    }
    .presentationDetents([.large])
  }

  private func price(_ title: String, text: Binding<String>) -> some View {
    LabeledContent(title) {
      TextField("不限", text: text)
        .keyboardType(.numberPad)
        .multilineTextAlignment(.trailing)
    }
  }

  private func option(_ name: String, count: Int) -> some View {
    let selected = draft.categories.contains(name)
    return Button {
      if selected {
        draft.categories.remove(name)
      } else {
        draft.categories.insert(name)
      }
    } label: {
      HStack {
        Text(name).foregroundStyle(Color.primary)
        Text("\(count)").foregroundStyle(Color.secondaryText)
        Spacer()
        if selected {
          Image(systemName: "checkmark").foregroundStyle(Color.brand)
        }
      }
    }
    .accessibilityLabel("\(name)，\(count) 件")
    .accessibilityAddTraits(selected ? .isSelected : [])
  }
}
