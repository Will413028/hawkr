import HawkrKit
import SwiftUI

enum Route: Hashable {
  case category(ProductCategory)
  case hashtag(HashtagSummary)
  case collection(id: String, title: String)

  var source: ProductSource {
    switch self {
    case .category(let category): .category(category)
    case .hashtag(let hashtag): .hashtag(name: hashtag.name, display: hashtag.display)
    case .collection(let id, let title): .collection(id: id, title: title)
    }
  }
}

extension View {
  func routeDestinations(client: HawkrClient) -> some View {
    navigationDestination(for: Route.self) { route in
      ProductListScreen(source: route.source, client: client)
    }
  }
}
