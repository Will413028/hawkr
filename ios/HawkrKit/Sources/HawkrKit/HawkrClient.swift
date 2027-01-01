import Connect
import Foundation
import HawkrAPI
import HawkrUIText

public struct HawkrClient: Sendable {
  private static let pageSize: Int32 = 20
  private static let trendingLimit: Int32 = 10
  private static let nameSuggestionLimit: Int32 = 10

  private let discovery: Hawkr_Discovery_V1alpha1_DiscoveryPublicServiceClient
  private let content: Hawkr_Content_V1alpha1_ContentPublicServiceClient
  private let catalog: Hawkr_Catalog_V1alpha1_CatalogPublicServiceClient
  private let identity: Hawkr_Identity_V1alpha1_IdentityPublicServiceClient
  private let account: Hawkr_Identity_V1alpha1_IdentityAppServiceClient
  private let buyer: Hawkr_Buyer_V1alpha1_BuyerAppServiceClient
  private let locale: UiLocale
  private let retrying: RetryingClient

  public init(
    baseURL: URL,
    language: String,
    appVersion: String,
    httpClient: any HTTPClientInterface = URLSessionHTTPClient(),
    token: @escaping @Sendable () async -> String? = { nil },
    timeout: TimeInterval = 15,
    sleep: @escaping @Sendable (Duration) async throws -> Void = { try await Task.sleep(for: $0) },
    jitter: @escaping @Sendable () -> Double = { Double.random(in: 0..<1) }
  ) {
    let transport = TransportErrorHTTPClient(base: httpClient)
    let client = RetryingClient(
      base: { remaining in
        ProtocolClient(
          httpClient: transport,
          config: ProtocolClientConfig(
            host: baseURL.absoluteString,
            networkProtocol: .connect,
            codec: ProtoCodec(),
            unaryGET: .alwaysEnabled,
            timeout: remaining
          ))
      },
      timeout: timeout, language: language, appVersion: appVersion, token: token, sleep: sleep,
      jitter: jitter)
    self.retrying = client
    self.discovery = Hawkr_Discovery_V1alpha1_DiscoveryPublicServiceClient(client: client)
    self.content = Hawkr_Content_V1alpha1_ContentPublicServiceClient(client: client)
    self.catalog = Hawkr_Catalog_V1alpha1_CatalogPublicServiceClient(client: client)
    self.identity = Hawkr_Identity_V1alpha1_IdentityPublicServiceClient(client: client)
    self.account = Hawkr_Identity_V1alpha1_IdentityAppServiceClient(client: client)
    self.buyer = Hawkr_Buyer_V1alpha1_BuyerAppServiceClient(client: client)
    self.locale = UiLocale(rawValue: language) ?? .zhTw
  }

  public func homeFeed() async throws -> HomeFeed {
    let message = try value(await discovery.listHomeBlocks(request: .init(), headers: [:]))
    return HomeFeed(
      blocks: message.blocks.map { HomeBlock($0, locale: locale) }, isPartial: message.partial)
  }

  public func banners() async throws -> [Banner] {
    let message = try value(await content.listLiveBanners(request: .init(), headers: [:]))
    return message.banners.map(Banner.init)
  }

  public func recommendedStores() async throws -> [StoreCard] {
    let message = try value(
      await discovery.suggestRecommendedSellers(request: .init(), headers: [:]))
    return message.sellers.compactMap(StoreCard.init)
  }

  public func categories() async throws -> [ProductCategory] {
    let message = try value(await catalog.listCategories(request: .init(), headers: [:]))
    return message.categories.compactMap(ProductCategory.init)
  }

  public func products(_ query: ProductQuery, pageToken: String? = nil) async throws -> ProductPage
  {
    var request = Hawkr_Catalog_V1alpha1_SearchProductsRequest()
    request.query = query.text
    request.filter = Hawkr_Catalog_V1alpha1_ProductFilter(query)
    request.sort = query.sort.proto
    request.pageSize = Self.pageSize
    request.pageToken = pageToken ?? ""
    let message = try value(await catalog.searchProducts(request: request, headers: [:]))
    return ProductPage(
      products: message.products.compactMap { ProductSummary($0, locale: locale) },
      nextPageToken: message.nextPageToken.nonEmpty,
      total: ProductTotal(message.totalSize, isLowerBound: message.totalSizeIsLowerBound),
      priceCurrencyCode: message.priceFilterCurrencyCode.nonEmpty)
  }

  public func collectionProducts(id: String, pageToken: String? = nil) async throws -> ProductPage {
    var request = Hawkr_Catalog_V1alpha1_ListCollectionProductsRequest()
    request.collectionID = id
    request.pageSize = Self.pageSize
    request.pageToken = pageToken ?? ""
    let message = try value(await catalog.listCollectionProducts(request: request, headers: [:]))
    return ProductPage(
      products: message.products.compactMap { ProductSummary($0, locale: locale) },
      nextPageToken: message.nextPageToken.nonEmpty,
      total: ProductTotal(message.totalSize, isLowerBound: message.totalSizeIsLowerBound),
      priceCurrencyCode: nil)
  }

  public func productFilterOptions(_ query: ProductQuery) async throws -> FilterOptions {
    var request = Hawkr_Catalog_V1alpha1_GetProductFilterOptionsRequest()
    request.query = query.text
    request.filter = Hawkr_Catalog_V1alpha1_ProductFilter(query)
    let message = try value(await catalog.getProductFilterOptions(request: request, headers: [:]))
    return FilterOptions(message)
  }

  public func productNameSuggestions(query: String) async throws -> [String] {
    var request = Hawkr_Catalog_V1alpha1_SuggestProductNamesRequest()
    request.query = query
    request.maxResults = Self.nameSuggestionLimit
    let message = try value(await catalog.suggestProductNames(request: request, headers: [:]))
    return message.names.filter { !$0.isEmpty }
  }

  public func trendingHashtags() async throws -> [HashtagSummary] {
    var request = Hawkr_Catalog_V1alpha1_SuggestTrendingHashtagsRequest()
    request.maxResults = Self.trendingLimit
    let message = try value(await catalog.suggestTrendingHashtags(request: request, headers: [:]))
    return message.hashtags.compactMap(HashtagSummary.init)
  }

  func loginNonce() async throws -> String {
    try value(await identity.issueAppLoginNonce(request: .init(), headers: [:])).nonce
  }

  func exchangeIDToken(_ idToken: String, provider: LoginProvider, nonce: String) async throws
    -> String
  {
    var request = Hawkr_Identity_V1alpha1_ExchangeIdTokenRequest()
    request.provider = provider.proto
    request.idToken = idToken
    request.nonce = nonce
    return try value(await identity.exchangeIDToken(request: request, headers: [:])).sessionToken
  }

  func accountSuspension() async throws -> Suspension? {
    let message = try value(await account.getSession(request: .init(), headers: [:]))
    return message.hasSuspension ? Suspension(message.suspension, locale: locale) : nil
  }

  func signOut(token: String) async throws {
    var holding = retrying
    holding.token = { token }
    let revoking = Hawkr_Identity_V1alpha1_IdentityAppServiceClient(client: holding)
    _ = try value(await revoking.signOut(request: .init(), headers: [:]))
  }

  func profile() async throws -> AccountProfile {
    AccountProfile(try value(await buyer.getProfile(request: .init(), headers: [:])).profile)
  }

  private func value<Output>(_ response: ResponseMessage<Output>) throws -> Output {
    switch response.result {
    case .success(let message):
      return message
    case .failure(let error):
      throw error.exception as? HawkrError ?? error
    }
  }
}

extension HomeBlock {
  init(_ block: Hawkr_Discovery_V1alpha1_HomeBlock, locale: UiLocale) {
    let kind: Kind =
      switch block.kind {
      case .collection: .collection
      case .recommendedSellers: .recommendedSellers
      case .posts: .posts
      case .unspecified, .UNRECOGNIZED: .unknown
      }
    self.init(
      position: Int(block.position), kind: kind, title: block.title, intro: block.intro,
      collectionID: block.hasCollectionID ? block.collectionID.nonEmpty : nil,
      products: block.products.compactMap { ProductSummary($0, locale: locale) })
  }
}
