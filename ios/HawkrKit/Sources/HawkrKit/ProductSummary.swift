public struct ProductSummary: Equatable, Sendable, Identifiable {
  public let id: String
  public let title: String
  public let minPrice: Money
  public let maxPrice: Money
  public let compareAtMinPrice: Money?
  public let compareAtMaxPrice: Money?
  public let ratingAverage: Double?
  public let reviewCount: Int
  public let storeName: String?
  public let coverImage: ImageTemplate?
  public let unavailableText: String?
}

public enum ProductTotal: Equatable, Sendable {
  case exact(Int)
  case moreThan(Int)
}

public struct ProductPage: Equatable, Sendable {
  public let products: [ProductSummary]
  public let nextPageToken: String?
  public let total: ProductTotal
  public let priceCurrencyCode: String?
}

public struct ProductCategory: Equatable, Hashable, Sendable, Identifiable {
  public let id: String
  public let name: String
  public let children: [ProductCategory]

  public init(id: String, name: String, children: [ProductCategory] = []) {
    self.id = id
    self.name = name
    self.children = children
  }
}

public struct FilterOptions: Equatable, Sendable {
  public let categoryCounts: [String: Int]
  public let onSaleCount: Int
  public let minPrice: Money?
  public let maxPrice: Money?
  public let total: ProductTotal
}

public struct HashtagSummary: Equatable, Hashable, Sendable {
  public let name: String
  public let display: String

  public init(name: String, display: String) {
    self.name = name
    self.display = display
  }
}
