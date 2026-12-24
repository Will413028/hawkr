public struct HomeCollection: Equatable, Sendable {
  public let position: Int
  public let collectionID: String?
  public let title: String
  public let intro: String
  public let products: [ProductSummary]
}

public struct HomeStores: Equatable, Sendable {
  public let position: Int
  public let title: String
  public let intro: String
  public let stores: [StoreCard]
}

public enum HomeSection: Equatable, Sendable, Identifiable {
  case collection(HomeCollection)
  case stores(HomeStores)

  public var id: Int {
    switch self {
    case .collection(let collection): collection.position
    case .stores(let stores): stores.position
    }
  }

  public var title: String {
    switch self {
    case .collection(let collection): collection.title
    case .stores(let stores): stores.title
    }
  }
}

public struct HomeContent: Equatable, Sendable {
  public let sections: [HomeSection]
  public let isPartial: Bool
}
