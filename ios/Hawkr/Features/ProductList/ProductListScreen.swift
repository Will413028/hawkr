import HawkrDesign
import HawkrKit
import SwiftUI

struct ProductListScreen: View {
  @State private var model: ProductListModel

  init(source: ProductSource, client: HawkrClient) {
    _model = State(initialValue: ProductListModel(source: source, client: client))
  }

  var body: some View {
    ProductListView(model: model, failureMessage: .commonErrorMessage) {
      EmptyStateView(.listEmpty, systemImage: "bag")
    }
    .navigationTitle(Text(verbatim: title))
    .navigationBarTitleDisplayMode(.inline)
  }

  private var title: String {
    switch model.source {
    case .category(let category): category.name
    case .hashtag(_, let display): "#\(display)"
    case .collection(_, let title): title
    case .search(let query): query
    }
  }
}
