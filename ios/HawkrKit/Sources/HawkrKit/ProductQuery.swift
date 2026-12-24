import HawkrAPI
import HawkrUIText

public enum ProductSort: CaseIterable, Equatable, Sendable {
  case relevance
  case latest
  case sales
  case priceAscending
  case priceDescending
  case rating

  public func text(language: String) -> String? {
    proto.uiText(UiLocale(rawValue: language) ?? .zhTw)
  }

  var proto: Hawkr_Catalog_V1alpha1_ProductSort {
    switch self {
    case .relevance: .relevance
    case .latest: .latest
    case .sales: .sales
    case .priceAscending: .priceAsc
    case .priceDescending: .priceDesc
    case .rating: .rating
    }
  }
}

public struct ProductCriteria: Equatable, Sendable {
  public var categoryIDs: [String]
  public var minPrice: Money?
  public var maxPrice: Money?
  public var onSaleOnly: Bool
  public var sort: ProductSort

  public init(
    categoryIDs: [String] = [], minPrice: Money? = nil, maxPrice: Money? = nil,
    onSaleOnly: Bool = false, sort: ProductSort = .latest
  ) {
    self.categoryIDs = categoryIDs
    self.minPrice = minPrice
    self.maxPrice = maxPrice
    self.onSaleOnly = onSaleOnly
    self.sort = sort
  }
}

public struct ProductQuery: Equatable, Sendable {
  public let text: String
  public let categoryIDs: [String]
  public let hashtags: [String]
  public let minPrice: Money?
  public let maxPrice: Money?
  public let onSaleOnly: Bool
  public let sort: ProductSort
}

public enum ProductSource: Equatable, Sendable {
  case category(ProductCategory)
  case hashtag(name: String, display: String)
  case collection(id: String, title: String)
  case search(query: String)

  public var isRefinable: Bool {
    if case .collection = self { false } else { true }
  }

  public var availableSorts: [ProductSort] {
    switch self {
    case .collection: []
    case .search: ProductSort.allCases
    case .category, .hashtag: ProductSort.allCases.filter { $0 != .relevance }
    }
  }

  public var defaultSort: ProductSort {
    if case .search = self { .relevance } else { .latest }
  }

  func normalized(_ criteria: ProductCriteria) -> ProductCriteria {
    var result = criteria
    if !availableSorts.contains(result.sort) { result.sort = defaultSort }
    var seen = Set<String>()
    result.categoryIDs = Array(
      result.categoryIDs.filter { !$0.isEmpty && seen.insert($0).inserted }
        .prefix(catalogProductFilterCategoryIdsMaxItems))
    return result
  }

  func query(_ criteria: ProductCriteria) -> ProductQuery? {
    var text = ""
    var categoryIDs = criteria.categoryIDs
    var hashtags: [String] = []
    switch self {
    case .collection:
      return nil
    case .category(let category):
      if categoryIDs.isEmpty { categoryIDs = [category.id] }
    case .hashtag(let name, _):
      hashtags = [name]
    case .search(let query):
      text = query
    }
    return ProductQuery(
      text: text, categoryIDs: categoryIDs, hashtags: hashtags, minPrice: criteria.minPrice,
      maxPrice: criteria.maxPrice, onSaleOnly: criteria.onSaleOnly, sort: criteria.sort)
  }
}
