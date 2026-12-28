import XCTest

enum FixedResponses {
  static let collectionTitle = "fixed-collection"
  static let collectionProduct = "fixed-collection-product"
  static let listedProduct = "fixed-listed-product"
  static let recentSearch = "fixed-recent"
  static let searchProduct = "fixed-search-product"
  static let filteredProduct = "fixed-filtered-product"

  static let memberName = "fixed-member"
  static let suspensionReason = "fixed-suspension-reason"

  enum Account {
    case member
    case suspended

    fileprivate var responses: String {
      let suspension =
        switch self {
        case .member: ""
        case .suspended:
          """
          "suspension": {
            "suspendedAt": "2026-12-20T04:00:00Z",
            "category": "POLICY_CATEGORY_FRAUD",
            "reason": "\(suspensionReason)"
          }
          """
        }
      return """
        ,
        "hawkr.identity.v1alpha1.IdentityAppService/GetSession": {\(suspension)},
        "hawkr.buyer.v1alpha1.BuyerAppService/GetProfile": {
          "profile": {"displayName": "\(memberName)"}
        }
        """
    }
  }

  static func json(account: Account?) -> String {
    let end = json.lastIndex(of: "}")!
    return json[..<end] + (account?.responses ?? "") + "}"
  }

  static let json = """
    {
      "hawkr.discovery.v1alpha1.DiscoveryPublicService/ListHomeBlocks": {
        "blocks": [
          {
            "position": 1,
            "kind": "HOME_BLOCK_KIND_COLLECTION",
            "collectionId": "fixed-collection-id",
            "title": "\(collectionTitle)",
            "intro": "fixed-intro",
            "products": [\(product("p1", collectionProduct)), \(product("p4", listedProduct))]
          },
          {"position": 2, "kind": "HOME_BLOCK_KIND_RECOMMENDED_SELLERS", "title": "fixed-sellers"}
        ]
      },
      "hawkr.discovery.v1alpha1.DiscoveryPublicService/SuggestRecommendedSellers": {
        "sellers": [
          {"store": {"id": "s1", "storeCode": "s1", "name": "fixed-store"}, "followerCount": 1200},
          {"store": {"id": "s2", "storeCode": "s2", "name": "fixed-second-store"}, "followerCount": 80}
        ]
      },
      "hawkr.content.v1alpha1.ContentPublicService/ListLiveBanners": {
        "banners": [
          {"id": "b1", "title": "fixed-banner"},
          {"id": "b2", "title": "fixed-second-banner"}
        ]
      },
      "hawkr.catalog.v1alpha1.CatalogPublicService/ListCollectionProducts": {
        "products": [\(product("p1", collectionProduct)), \(product("p4", listedProduct))],
        "totalSize": 2
      },
      "hawkr.catalog.v1alpha1.CatalogPublicService/SearchProducts": [
        {
          "products": [\(product("p2", searchProduct))],
          "totalSize": 1000,
          "totalSizeIsLowerBound": true,
          "priceFilterCurrencyCode": "TWD"
        },
        {
          "products": [\(product("p3", filteredProduct))],
          "totalSize": 1,
          "priceFilterCurrencyCode": "TWD"
        }
      ],
      "hawkr.catalog.v1alpha1.CatalogPublicService/GetProductFilterOptions": {
        "categories": [{"categoryId": "c1", "productCount": 12}],
        "onSaleProductCount": 3,
        "minPrice": {"currencyCode": "TWD", "units": "190"},
        "maxPrice": {"currencyCode": "TWD", "units": "3980"},
        "totalSize": 1
      },
      "hawkr.catalog.v1alpha1.CatalogPublicService/ListCategories": {
        "categories": [
          {"id": "c1", "name": "fixed-category", "children": [{"id": "c2", "name": "fixed-child"}]}
        ]
      },
      "hawkr.catalog.v1alpha1.CatalogPublicService/SuggestTrendingHashtags": {
        "hashtags": [
          {"name": "fixed-tag", "display": "fixed-tag"},
          {"name": "fixed-second-tag", "display": "fixed-second-tag"}
        ]
      },
      "hawkr.catalog.v1alpha1.CatalogPublicService/SuggestProductNames": {
        "names": ["fixed-suggestion"]
      }
    }
    """

  private static func product(_ id: String, _ title: String) -> String {
    """
    {
      "id": "\(id)",
      "title": "\(title)",
      "minPrice": {"currencyCode": "TWD", "units": "1280"},
      "maxPrice": {"currencyCode": "TWD", "units": "1580"},
      "compareAtMinPrice": {"currencyCode": "TWD", "units": "1880"},
      "ratingAverage": 4.8,
      "reviewCount": 126,
      "store": {"name": "fixed-store"},
      "availability": "PRODUCT_AVAILABILITY_IN_STOCK"
    }
    """
  }
}

extension XCUIApplication {
  @MainActor
  static func launchedWithFixedResponses(
    contentSize: String? = nil, account: FixedResponses.Account? = nil
  ) -> XCUIApplication {
    let app = XCUIApplication()
    app.launchEnvironment["HAWKR_FIXED_RESPONSES_JSON"] = FixedResponses.json(account: account)
    if account != nil {
      app.launchEnvironment["HAWKR_FIXED_SESSION_TOKEN"] = "fixed-session-token"
    }
    app.launchArguments += ["-recentSearches", "(\"\(FixedResponses.recentSearch)\")"]
    if let contentSize {
      app.launchArguments += ["-UIPreferredContentSizeCategoryName", contentSize]
    }
    app.launch()
    return app
  }

  @MainActor
  func openTab(
    _ name: String, showing content: XCUIElement, file: StaticString = #filePath,
    line: UInt = #line
  ) {
    let tab = tabBars.buttons[name]
    for _ in 0..<3 {
      if tab.exists {
        tab.tap()
      }
      if content.waitForExistence(timeout: 10) {
        return
      }
    }
    XCTFail("tab \(name) never showed its content", file: file, line: line)
  }

  @MainActor
  func element(containing text: String) -> XCUIElement {
    descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", text)).firstMatch
  }
}
