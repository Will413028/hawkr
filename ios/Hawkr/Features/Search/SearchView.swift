import HawkrDesign
import HawkrKit
import SwiftUI

struct SearchView: View {
  let model: SearchModel
  let categories: CategoriesModel
  let client: HawkrClient
  @State private var path: [Route] = []
  @FocusState private var isFieldFocused: Bool

  var body: some View {
    NavigationStack(path: $path) {
      content
        .navigationTitle(.searchTitle)
        .navigationBarTitleDisplayMode(.inline)
        .searchable(
          text: Binding(
            get: { model.text },
            set: { model.update(text: $0, isComposing: !$0.isEmpty && model.isComposing) }),
          placement: .navigationBarDrawer(displayMode: .always),
          prompt: Text(.searchPrompt)
        )
        .searchFocused($isFieldFocused)
        .searchPresentationToolbarBehavior(.avoidHidingContent)
        .onSubmit(of: .search) {
          model.submit()
        }
        .onReceive(
          NotificationCenter.default.publisher(for: UITextField.textDidChangeNotification)
        ) { notification in
          guard let field = notification.object as? UISearchTextField else { return }
          model.update(text: field.text ?? "", isComposing: field.markedTextRange != nil)
        }
        .routeDestinations(client: client)
    }
  }

  @ViewBuilder
  private var content: some View {
    switch model.phase {
    case .idle:
      SearchStartView(model: model, submit: submit) { path.append(.hashtag($0)) }
    case .suggesting(let names):
      List(names, id: \.self) { name in
        Button {
          submit(name)
        } label: {
          Label {
            Text(verbatim: name)
              .foregroundStyle(Color.primary)
          } icon: {
            Image(systemName: "magnifyingglass")
          }
          .frame(minHeight: 44)
        }
      }
      .listStyle(.plain)
    case .results(let list):
      ProductListView(model: list, failureMessage: .searchErrorMessage) {
        SearchNoResultsView(
          query: query(of: list), model: model, categories: categories,
          selectHashtag: { path.append(.hashtag($0)) },
          selectCategory: { path.append(.category($0)) })
      }
      .id(ObjectIdentifier(list))
    }
  }

  private func query(of list: ProductListModel) -> String {
    if case .search(let query) = list.source { query } else { model.text }
  }

  private func submit(_ query: String) {
    isFieldFocused = false
    model.submit(query)
  }
}
