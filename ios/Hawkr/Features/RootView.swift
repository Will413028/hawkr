import HawkrKit
import SwiftUI

struct RootView: View {
  private let client: HawkrClient
  private let auth: AuthModel
  private let settings: LoginSettings
  @State private var home: HomeModel
  @State private var categories: CategoriesModel
  @State private var search: SearchModel

  init(services: AppServices) {
    let client = services.client
    self.client = client
    auth = services.auth
    settings = services.settings
    _home = State(initialValue: HomeModel(client: client))
    _categories = State(initialValue: CategoriesModel(client: client))
    _search = State(initialValue: SearchModel(client: client, recent: RecentSearches()))
  }

  var body: some View {
    TabView {
      Tab {
        HomeView(model: home, client: client)
      } label: {
        Label(.homeTitle, systemImage: "house")
      }
      Tab {
        CategoriesView(model: categories, client: client)
      } label: {
        Label(.categoriesTitle, systemImage: "square.grid.2x2")
      }
      Tab {
        AccountView(auth: auth, settings: settings)
      } label: {
        Label(.accountTitle, systemImage: "person.crop.circle")
      }
      Tab(role: .search) {
        SearchView(model: search, categories: categories, client: client)
      } label: {
        Label(.searchTitle, systemImage: "magnifyingglass")
      }
    }
  }
}
