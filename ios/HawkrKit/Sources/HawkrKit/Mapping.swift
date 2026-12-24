import Foundation
import HawkrAPI
import HawkrUIText

extension String {
  var nonEmpty: String? { isEmpty ? nil : self }
}

extension ImageTemplate {
  init?(_ image: Hawkr_Common_V1alpha1_Image) {
    guard !image.uriTemplate.isEmpty else { return nil }
    self.init(uriTemplate: image.uriTemplate)
  }
}

extension ProductSummary {
  init?(_ summary: Hawkr_Catalog_V1alpha1_ProductSummary, locale: UiLocale) {
    guard !summary.id.isEmpty,
      let minPrice = try? Money(summary.minPrice),
      let maxPrice = try? Money(summary.maxPrice)
    else { return nil }
    var compareAtMinPrice: Money?
    var compareAtMaxPrice: Money?
    if summary.hasCompareAtMinPrice {
      guard let low = try? Money(summary.compareAtMinPrice) else { return nil }
      compareAtMinPrice = low
      if summary.hasCompareAtMaxPrice {
        guard let high = try? Money(summary.compareAtMaxPrice) else { return nil }
        compareAtMaxPrice = high
      }
    }
    self.init(
      id: summary.id, title: summary.title, minPrice: minPrice, maxPrice: maxPrice,
      compareAtMinPrice: compareAtMinPrice, compareAtMaxPrice: compareAtMaxPrice,
      ratingAverage: summary.hasRatingAverage ? Double(summary.ratingAverage) : nil,
      reviewCount: Int(summary.reviewCount),
      storeName: summary.store.hasName ? summary.store.name.nonEmpty : nil,
      coverImage: ImageTemplate(summary.coverImage),
      unavailableText: summary.availability == .inStock
        ? nil : summary.availability.uiText(locale))
  }
}

extension ProductTotal {
  init(_ size: Int32, isLowerBound: Bool) {
    self = isLowerBound ? .moreThan(Int(size)) : .exact(Int(size))
  }
}

extension ProductCategory {
  init?(_ category: Hawkr_Catalog_V1alpha1_Category) {
    guard !category.id.isEmpty, !category.name.isEmpty else { return nil }
    self.init(
      id: category.id, name: category.name,
      children: category.children.compactMap(ProductCategory.init))
  }
}

extension FilterOptions {
  init(_ response: Hawkr_Catalog_V1alpha1_GetProductFilterOptionsResponse) {
    self.init(
      categoryCounts: Dictionary(
        response.categories.map { ($0.categoryID, Int($0.productCount)) },
        uniquingKeysWith: { first, _ in first }),
      onSaleCount: Int(response.onSaleProductCount),
      minPrice: response.hasMinPrice ? try? Money(response.minPrice) : nil,
      maxPrice: response.hasMaxPrice ? try? Money(response.maxPrice) : nil,
      total: ProductTotal(response.totalSize, isLowerBound: response.totalSizeIsLowerBound))
  }
}

extension Hawkr_Catalog_V1alpha1_ProductFilter {
  init(_ query: ProductQuery) {
    self.init()
    categoryIds = query.categoryIDs
    hashtags = query.hashtags
    if let minPrice = query.minPrice { priceMin = minPrice.minorUnits }
    if let maxPrice = query.maxPrice { priceMax = maxPrice.minorUnits }
    onSale = query.onSaleOnly
  }
}

extension HashtagSummary {
  init?(_ hashtag: Hawkr_Catalog_V1alpha1_HashtagCount) {
    guard !hashtag.name.isEmpty else { return nil }
    self.init(name: hashtag.name, display: hashtag.display.nonEmpty ?? hashtag.name)
  }
}

extension StoreCard {
  init?(_ seller: Hawkr_Discovery_V1alpha1_RecommendedSeller) {
    let store = seller.store
    guard !store.id.isEmpty else { return nil }
    self.init(
      id: store.id, storeCode: store.storeCode,
      name: store.hasName ? store.name.nonEmpty : nil, logo: ImageTemplate(store.logo),
      ratingAverage: store.hasRatingAverage ? Double(store.ratingAverage) : nil,
      reviewCount: store.hasReviewCount ? Int(store.reviewCount) : nil,
      followerCount: seller.hasFollowerCount ? Int(seller.followerCount) : nil)
  }
}

extension Banner {
  init(_ banner: Hawkr_Content_V1alpha1_Banner) {
    self.init(
      id: banner.id, title: banner.title, buttonText: banner.buttonText.nonEmpty,
      previewImage: ImageTemplate(banner.previewImage), action: Action(banner))
  }
}

extension Banner.Action {
  init(_ banner: Hawkr_Content_V1alpha1_Banner) {
    switch banner.action.kind {
    case .popup:
      self = ImageTemplate(banner.popupImage).map(Self.popup) ?? .none
    case .url(let text):
      self = webURL(text).map(Self.url) ?? .none
    case .productID(let id):
      self = id.isEmpty ? .none : .product(id: id)
    case .postID(let id):
      self = id.isEmpty ? .none : .post
    case nil:
      self = .none
    }
  }
}

private func webURL(_ text: String) -> URL? {
  guard let url = URL(string: text),
    let scheme = url.scheme?.lowercased(), ["http", "https"].contains(scheme),
    url.host()?.isEmpty == false
  else { return nil }
  return url
}

extension LoginProvider {
  var proto: Hawkr_Identity_V1alpha1_LoginProvider {
    switch self {
    case .google: .google
    case .line: .line
    }
  }
}

extension AccountProfile {
  init(_ profile: Hawkr_Buyer_V1alpha1_Profile) {
    self.init(displayName: profile.displayName, avatar: ImageTemplate(profile.avatar))
  }
}

extension Suspension {
  init(_ suspension: Hawkr_Identity_V1alpha1_Suspension, locale: UiLocale) {
    self.init(
      suspendedAt: suspension.suspendedAt.date, category: suspension.category.uiText(locale),
      reason: suspension.reason.nonEmpty)
  }
}
