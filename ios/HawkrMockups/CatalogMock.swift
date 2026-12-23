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

struct ProductListMock: View {
  let source: ListSource
  let phase: Phase
  @State private var child: String?
  @State private var sort = "最新上架"
  @State private var filtering: Bool
  @State private var filtered: Bool

  init(source: ListSource, phase: Phase, filtering: Bool = false) {
    self.source = source
    self.phase = phase
    _filtering = State(initialValue: filtering)
    _filtered = State(initialValue: phase == .empty)
  }

  var body: some View {
    content
      .navigationTitle(source.title)
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        if source.canRefine {
          RefineToolbar(
            sorts: ["最新上架", "銷量最高", "價格低到高", "價格高到低", "評分最高"], sort: $sort,
            filtering: $filtering, filtered: filtered)
        }
      }
      .sheet(isPresented: $filtering) {
        FilterSheet(filtered: $filtered)
      }
      .safeAreaInset(edge: .top, spacing: 0) {
        if !source.children.isEmpty {
          childChips
        }
      }
  }

  private var childChips: some View {
    ScrollView(.horizontal) {
      HStack(spacing: 8) {
        Chip(title: "全部", selected: child == nil) { child = nil }
        ForEach(source.children, id: \.self) { name in
          Chip(title: name, selected: child == name) { child = name }
        }
      }
    }
    .contentMargins(.horizontal, 16, for: .scrollContent)
    .scrollIndicators(.hidden)
    .padding(.vertical, 8)
  }

  @ViewBuilder
  private var content: some View {
    switch phase {
    case .loaded: grid
    case .loading: grid.redacted(reason: .placeholder).disabled(true)
    case .empty:
      if filtered {
        NoMatchView { filtered = false }
      } else {
        ContentUnavailableView("這裡還沒有商品", systemImage: "bag")
      }
    case .failed: FailedView()
    }
  }

  private var grid: some View {
    ScrollView {
      ProductGrid(products: MockData.products)
        .padding(16)
      Text("已顯示全部商品")
        .font(.footnote)
        .foregroundStyle(Color.secondaryText)
        .padding(.bottom, 24)
    }
  }
}

struct NoMatchView: View {
  let clear: () -> Void

  var body: some View {
    ContentUnavailableView {
      Label("沒有符合條件的商品", systemImage: "line.3.horizontal.decrease")
    } description: {
      Text("放寬價格或換個分類再試一次。")
    } actions: {
      Button("清除篩選", action: clear)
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
  @Binding var filtered: Bool
  var showsCategories = false
  @State private var minimum = ""
  @State private var maximum = ""
  @State private var onSale = false
  @State private var category = "全部"

  private var invalid: Bool {
    guard let low = Int(minimum), let high = Int(maximum) else { return false }
    return high < low
  }

  var body: some View {
    NavigationStack {
      Form {
        if showsCategories {
          Section {
            Picker("分類", selection: $category) {
              Text("全部").tag("全部")
              ForEach(MockData.categories) { Text($0.name).tag($0.name) }
            }
          }
        }
        Section {
          LabeledContent("最低價") {
            TextField("不限", text: $minimum)
              .keyboardType(.numberPad)
              .multilineTextAlignment(.trailing)
          }
          LabeledContent("最高價") {
            TextField("不限", text: $maximum)
              .keyboardType(.numberPad)
              .multilineTextAlignment(.trailing)
          }
        } header: {
          Text("價格（NT$）")
        } footer: {
          if invalid {
            Text("最高價不可低於最低價").foregroundStyle(.red)
          }
        }
        Section {
          Toggle("只看特價", isOn: $onSale)
            .tint(Color.brand)
        }
        Section {
          Button("清除篩選") {
            minimum = ""
            maximum = ""
            onSale = false
            category = "全部"
          }
        }
      }
      .navigationTitle("篩選")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("取消", systemImage: "xmark") { dismiss() }
        }
        ToolbarItem(placement: .confirmationAction) {
          Button {
            filtered = onSale || !minimum.isEmpty || !maximum.isEmpty || category != "全部"
            dismiss()
          } label: {
            Label("套用", systemImage: "checkmark").foregroundStyle(Color.onBrand)
          }
          .disabled(invalid)
        }
      }
    }
    .presentationDetents([.medium, .large])
  }
}
