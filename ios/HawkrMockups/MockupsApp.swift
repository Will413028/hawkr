import SwiftUI

enum Route: Hashable {
  case list(ListSource, Phase)
  case filter(ListSource)
  case applied(ListSource)
  case store(StoreState)
  case reviews(ReviewsState)
  case product(ProductState)
}

enum MockTab: Hashable {
  case home, categories, account, search
}

struct Scenario: Identifiable {
  let id: String
  let group: String
  let title: String
  var tab = MockTab.home
  var home = Phase.loaded
  var partial = false
  var categories = Phase.loaded
  var path: [Route] = []
  var search = SearchState.idle
  var account = AccountState.guest
  var login: LoginState?

  private static let clothing = ListSource.category(MockData.categories[0])

  private static func home(_ id: String, _ title: String, _ phase: Phase, partial: Bool = false)
    -> Scenario
  {
    Scenario(id: id, group: "首頁", title: title, home: phase, partial: partial)
  }

  private static func category(_ id: String, _ title: String, _ phase: Phase) -> Scenario {
    Scenario(id: id, group: "分類", title: title, tab: .categories, categories: phase)
  }

  private static func list(_ id: String, _ title: String, _ route: Route) -> Scenario {
    Scenario(id: id, group: "列表與篩選", title: title, tab: .categories, path: [route])
  }

  private static func search(_ id: String, _ title: String, _ state: SearchState) -> Scenario {
    Scenario(id: id, group: "搜尋", title: title, tab: .search, search: state)
  }

  private static func product(_ id: String, _ title: String, _ state: ProductState) -> Scenario {
    Scenario(id: id, group: "商品頁", title: title, path: [.product(state)])
  }

  private static func store(_ id: String, _ title: String, _ state: StoreState) -> Scenario {
    Scenario(id: id, group: "店家頁", title: title, path: [.store(state)])
  }

  private static func reviews(_ id: String, _ title: String, _ state: ReviewsState) -> Scenario {
    Scenario(id: id, group: "評價列表", title: title, path: [.reviews(state)])
  }

  private static func login(_ id: String, _ title: String, _ state: LoginState) -> Scenario {
    Scenario(id: id, group: "登入", title: title, tab: .account, login: state)
  }

  private static func account(_ id: String, _ title: String, _ state: AccountState) -> Scenario {
    Scenario(id: id, group: "我的", title: title, tab: .account, account: state)
  }

  static let all = [
    home("home", "內容（可從這裡走完整流程）", .loaded),
    home("home-partial", "部分區塊失敗", .loaded, partial: true),
    home("home-loading", "載入中", .loading),
    home("home-empty", "空", .empty),
    home("home-failed", "錯誤", .failed),
    category("categories", "內容", .loaded),
    category("categories-loading", "載入中", .loading),
    category("categories-empty", "空", .empty),
    category("categories-failed", "錯誤", .failed),
    list("list", "內容", .list(clothing, .loaded)),
    list("list-collection", "首頁區塊的查看全部", .list(.collection("編輯推薦"), .loaded)),
    list("list-filter", "篩選", .filter(clothing)),
    list("list-applied", "已套用條件", .applied(clothing)),
    list("list-loading", "載入中", .list(clothing, .loading)),
    list("list-empty", "沒有符合條件的商品", .list(clothing, .empty)),
    list("list-failed", "錯誤", .list(clothing, .failed)),
    search("search", "尚未輸入", .idle),
    search("search-no-trending", "熱門標籤讀不到", .idleWithoutTrending),
    search("search-suggesting", "輸入中的建議", .suggesting),
    search("search-results", "結果", .results),
    search("search-loading", "載入中", .loading),
    search("search-empty", "沒有結果", .empty),
    search("search-failed", "錯誤", .failed),
    product("product", "兩軸規格", .loaded),
    product("product-single", "單一規格", .singleSKU),
    product("product-soldout", "全部售完", .soldOut),
    product("product-discontinued", "已停售", .discontinued),
    product("product-no-reviews", "尚無評價", .noReviews),
    product("product-loading", "載入中", .loading),
    product("product-not-found", "找不到商品", .notFound),
    product("product-failed", "錯誤", .failed),
    store("store", "內容", .loaded),
    store("store-loading", "載入中", .loading),
    store("store-empty", "沒有商品", .empty),
    store("store-not-found", "找不到店家", .notFound),
    store("store-failed", "錯誤", .failed),
    reviews("reviews", "內容", .loaded),
    reviews("reviews-loading", "載入中", .loading),
    reviews("reviews-empty", "沒有符合條件的評價", .empty),
    reviews("reviews-failed", "錯誤", .failed),
    reviews("reviews-report", "檢舉", .reporting),
    login("login", "選擇方式", .idle),
    login("login-progress", "登入中", .inProgress),
    login("login-failed", "失敗", .failed),
    login("login-not-configured", "尚未設定", .notConfigured),
    account("account-guest", "訪客", .guest),
    account("account", "已登入", .member),
    account("account-loading", "載入中", .loading),
    account("account-failed", "讀不到帳號資料", .failed),
    account("account-suspended", "停權", .suspended),
    account("account-suspended-bare", "停權但讀不到紀錄", .suspendedWithoutRecord),
  ]
}

struct ShellMock: View {
  let scenario: Scenario
  @State private var tab: MockTab
  @State private var homePath: [Route]
  @State private var categoryPath: [Route]

  init(scenario: Scenario) {
    self.scenario = scenario
    _tab = State(initialValue: scenario.tab)
    _homePath = State(initialValue: scenario.tab == .home ? scenario.path : [])
    _categoryPath = State(initialValue: scenario.tab == .categories ? scenario.path : [])
  }

  var body: some View {
    TabView(selection: $tab) {
      Tab("首頁", systemImage: "house", value: MockTab.home) {
        NavigationStack(path: $homePath) {
          HomeMock(phase: scenario.home, partial: scenario.partial).withRoutes()
        }
      }
      Tab("分類", systemImage: "square.grid.2x2", value: MockTab.categories) {
        NavigationStack(path: $categoryPath) {
          CategoriesMock(phase: scenario.categories).withRoutes()
        }
      }
      Tab("我的", systemImage: "person", value: MockTab.account) {
        NavigationStack {
          AccountMock(state: scenario.account, login: scenario.login)
        }
      }
      Tab(value: MockTab.search, role: .search) {
        NavigationStack {
          SearchMock(state: scenario.search).withRoutes()
        }
      }
    }
    .tint(Color.brand)
  }
}

extension View {
  fileprivate func withRoutes() -> some View {
    navigationDestination(for: Route.self) { route in
      switch route {
      case .list(let source, let phase): ProductListMock(source: source, phase: phase)
      case .filter(let source): ProductListMock(source: source, phase: .loaded, filtering: true)
      case .applied(let source):
        ProductListMock(
          source: source, phase: .loaded,
          filters: Filters(categories: ["上衣", "外套"], maximum: "1000", onSale: true))
      case .store(let state): StoreMock(state: state)
      case .reviews(let state): ReviewsMock(state: state)
      case .product(let state): ProductMock(state: state)
      }
    }
  }
}

struct IndexView: View {
  @State private var opened: Scenario?
  @AppStorage("dark") private var dark = false

  private var groups: [String] {
    Scenario.all.reduce(into: []) { names, scenario in
      if names.last != scenario.group { names.append(scenario.group) }
    }
  }

  var body: some View {
    NavigationStack {
      List {
        Section {
          Toggle("深色模式", isOn: $dark)
        } footer: {
          Text("開啟畫面後，點最上方的「回目錄」離開。")
        }
        ForEach(groups, id: \.self) { group in
          Section(group) {
            ForEach(Scenario.all.filter { $0.group == group }) { scenario in
              Button(scenario.title) { opened = scenario }
            }
          }
        }
      }
      .navigationTitle("畫面稿")
    }
    .fullScreenCover(item: $opened) { scenario in
      VStack(spacing: 0) {
        Button("回目錄") { opened = nil }
          .font(.footnote)
          .frame(maxWidth: .infinity, minHeight: 32)
        ShellMock(scenario: scenario)
      }
      .preferredColorScheme(dark ? .dark : .light)
    }
    .preferredColorScheme(dark ? .dark : .light)
  }
}

@main
struct MockupsApp: App {
  private var requested: Scenario? {
    let id = UserDefaults.standard.string(forKey: "screen")
    return Scenario.all.first { $0.id == id }
  }

  var body: some Scene {
    WindowGroup {
      if let requested {
        ShellMock(scenario: requested)
      } else {
        IndexView()
      }
    }
  }
}
