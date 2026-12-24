import Foundation
import HawkrAPI
import HawkrUIText
import Testing

@testable import HawkrKit

private let search = "SearchProducts"
private let collection = "ListCollectionProducts"
private let shoes = ProductCategory(
  id: "shoes", name: "Shoes",
  children: [ProductCategory(id: "boots", name: "Boots")])

@MainActor
@Suite(.timeLimit(.minutes(1))) struct ProductListModelTests {
  private let server = TestServer()

  private func model(_ source: ProductSource = .category(shoes)) -> ProductListModel {
    ProductListModel(source: source, client: server.client)
  }

  private func sent() throws -> [Hawkr_Catalog_V1alpha1_SearchProductsRequest] {
    try server.requests(search, as: Hawkr_Catalog_V1alpha1_SearchProductsRequest.self)
  }

  private func content(_ model: ProductListModel) -> ProductListModel.Content? {
    if case .loaded(let content) = model.state { content } else { nil }
  }

  private func ids(_ model: ProductListModel) -> [String]? {
    content(model)?.products.map(\.id)
  }

  @Test func startsLoading() {
    #expect(model().state == .loading)
  }

  @Test func loadsTheTopCategoryWithTheLatestSort() async throws {
    server.on(search, productPage(["a", "b"], next: "t2", total: 42))
    let model = model()

    await model.load()

    let request = try #require(try sent().first)
    #expect(request.filter.categoryIds == ["shoes"])
    #expect(request.query.isEmpty)
    #expect(request.sort == .latest)
    #expect(request.pageToken.isEmpty)
    #expect(ids(model) == ["a", "b"])
    #expect(content(model)?.total == .exact(42))
    #expect(content(model)?.paging == .more)
  }

  @Test func reportsALowerBoundTotal() async {
    server.on(search, productPage(["a"], total: 1000, lowerBound: true))
    let model = model()

    await model.load()

    #expect(content(model)?.total == .moreThan(1000))
    #expect(content(model)?.paging == .end)
  }

  @Test func isEmptyWithoutProducts() async {
    server.on(search, productPage([], total: 0))
    let model = model()

    await model.load()

    #expect(model.state == .empty)
  }

  @Test func failsAndRecoversOnRetry() async {
    server.on(search, .failed(), productPage(["a"]))
    let model = model()

    await model.load()
    #expect(model.state == .failed)
    await model.load()

    #expect(ids(model) == ["a"])
  }

  @Test func keepsTheContentWhenARefreshFails() async {
    server.on(search, productPage(["a"]), .failed())
    let model = model()

    await model.load()
    await model.load()

    #expect(ids(model) == ["a"])
  }

  @Test func keepsLoadingWhenTheTaskIsCancelled() async {
    server.on(search, .failed())
    let model = model()

    let task = Task { await model.load() }
    task.cancel()
    await task.value

    #expect(model.state == .loading)
  }

  @Test func continuesWithTheNextPageWithoutDuplicates() async throws {
    server.on(
      search, productPage(["a", "b"], next: "t2"), productPage(["b", "c", "c"], total: 3))
    let model = model()

    await model.load()
    await model.loadNextPage()

    #expect(try sent().map(\.pageToken) == ["", "t2"])
    #expect(ids(model) == ["a", "b", "c"])
    #expect(content(model)?.paging == .end)
    await model.loadNextPage()
    #expect(server.count(search) == 2)
  }

  @Test func keepsReadingPastAPageOfDuplicates() async throws {
    server.on(
      search, productPage(["a"], next: "t2"), productPage(["a"], next: "t3"),
      productPage(["b"], next: "t4"))
    let model = model()

    await model.load()
    await model.loadNextPage()

    #expect(try sent().map(\.pageToken) == ["", "t2", "t3"])
    #expect(ids(model) == ["a", "b"])
    #expect(content(model)?.paging == .more)
  }

  @Test func allowsOnlyOneNextPageRequestAtATime() async {
    server.on(search, productPage(["a"], next: "t2"))
    let model = model()
    await model.load()
    server.hold(search)

    let first = Task { await model.loadNextPage() }
    await server.reached(search, 2)
    await model.loadNextPage()
    #expect(server.count(search) == 2)
    #expect(content(model)?.paging == .loading)
    server.release(search, 0, productPage(["b"]))
    await first.value

    #expect(ids(model) == ["a", "b"])
  }

  @Test func keepsTheContentAndRetriesAFailedNextPage() async throws {
    server.on(search, productPage(["a"], next: "t2"), .failed(), productPage(["b"]))
    let model = model()
    await model.load()

    await model.loadNextPage()
    #expect(ids(model) == ["a"])
    #expect(content(model)?.paging == .failed)
    await model.loadNextPage()

    #expect(try sent().map(\.pageToken) == ["", "t2", "t2"])
    #expect(ids(model) == ["a", "b"])
  }

  @Test func restartsFromTheFirstPageWhenThePageTokenIsRejected() async throws {
    server.on(
      search, productPage(["a"], next: "t2"), .failed("invalid_argument", status: 400),
      productPage(["z"]))
    let model = model()
    await model.load()

    await model.loadNextPage()

    #expect(try sent().map(\.pageToken) == ["", "t2", ""])
    #expect(ids(model) == ["z"])
  }

  @Test func doesNotReuseARejectedTokenWhenTheRestartFails() async throws {
    server.on(
      search, productPage(["a"], next: "t2"), .invalidField("page_token"), .failed(),
      productPage(["z"]))
    let model = model()
    await model.load()

    await model.loadNextPage()
    #expect(ids(model) == ["a"])
    #expect(content(model)?.paging == .failed)
    await model.loadNextPage()

    #expect(try sent().map(\.pageToken) == ["", "t2", "", ""])
    #expect(ids(model) == ["z"])
  }

  @Test func dropsAFirstPageOfEarlierCriteriaThatArrivesLate() async throws {
    server.hold(search)
    let model = model()

    let first = Task { await model.load() }
    await server.reached(search, 1)
    let second = Task { await model.apply(ProductCriteria(onSaleOnly: true)) }
    await server.reached(search, 2)
    server.release(search, 1, productPage(["new"]))
    await second.value
    server.release(search, 0, productPage(["old"]))
    await first.value

    #expect(ids(model) == ["new"])
    #expect(try sent().map(\.filter.onSale) == [false, true])
  }

  @Test func dropsANextPageOfEarlierCriteriaThatArrivesLate() async {
    server.on(search, productPage(["a"], next: "t2"))
    let model = model()
    await model.load()
    server.hold(search)

    let next = Task { await model.loadNextPage() }
    await server.reached(search, 2)
    let applied = Task { await model.apply(ProductCriteria(onSaleOnly: true)) }
    await server.reached(search, 3)
    server.release(search, 1, productPage(["new"], next: "n2"))
    await applied.value
    server.release(search, 0, productPage(["old"]))
    await next.value

    #expect(ids(model) == ["new"])
    #expect(content(model)?.paging == .more)
  }

  @Test func readsTheNewCriteriaFromTheFirstPage() async throws {
    server.on(search, productPage(["a"], next: "t2"), productPage(["b"]))
    let model = model()
    await model.load()

    await model.apply(
      ProductCriteria(
        categoryIDs: ["boots"], minPrice: Money(majorUnits: 5, currencyCode: "USD"),
        maxPrice: Money(majorUnits: 9, currencyCode: "USD"), onSaleOnly: true,
        sort: .priceDescending))

    let request = try #require(try sent().last)
    #expect(request.pageToken.isEmpty)
    #expect(request.filter.categoryIds == ["boots"])
    #expect(request.filter.priceMin == 500)
    #expect(request.filter.priceMax == 900)
    #expect(request.filter.onSale)
    #expect(request.sort == .priceDesc)
    #expect(ids(model) == ["b"])
  }

  @Test func omitsUnsetPrices() async throws {
    server.on(search, productPage(["a"]))

    await model().load()

    let request = try #require(try sent().first)
    #expect(!request.filter.hasPriceMin)
    #expect(!request.filter.hasPriceMax)
  }

  @Test func neverSendsRelevanceOutsideSearch() async throws {
    server.on(search, productPage(["a"]))
    let model = model()

    await model.apply(ProductCriteria(onSaleOnly: true, sort: .relevance))

    #expect(try sent().map(\.sort) == [.latest])
    #expect(!model.source.availableSorts.contains(.relevance))
    #expect(model.source.availableSorts.count == 5)
  }

  @Test func searchesByRelevanceByDefault() async throws {
    server.on(search, productPage(["a"]))
    let model = model(.search(query: "lamp"))

    await model.load()

    let request = try #require(try sent().first)
    #expect(request.query == "lamp")
    #expect(request.sort == .relevance)
    #expect(request.filter.categoryIds.isEmpty)
    #expect(model.source.availableSorts.count == 6)
  }

  @Test func filtersAHashtagListByItsName() async throws {
    server.on(search, productPage(["a"]))

    await model(.hashtag(name: "camp", display: "Camp")).load()

    #expect(try sent().map(\.filter.hashtags) == [["camp"]])
  }

  @Test func readsACollectionWithoutCriteria() async throws {
    var page = Hawkr_Catalog_V1alpha1_ListCollectionProductsResponse()
    page.products = [product("a")]
    page.nextPageToken = "c2"
    var last = page
    last.products = [product("b")]
    last.nextPageToken = ""
    server.on(collection, .message(page), .message(last))
    let model = model(.collection(id: "c1", title: "Picks"))
    await model.load()

    await model.apply(ProductCriteria(onSaleOnly: true, sort: .sales))
    await model.loadNextPage()

    let requests = try server.requests(
      collection, as: Hawkr_Catalog_V1alpha1_ListCollectionProductsRequest.self)
    #expect(requests.map(\.collectionID) == ["c1", "c1"])
    #expect(requests.map(\.pageToken) == ["", "c2"])
    #expect(server.count(search) == 0)
    #expect(ids(model) == ["a", "b"])
    #expect(model.source.availableSorts.isEmpty)
  }

  @Test func capsTheSelectedCategories() async throws {
    server.on(search, productPage(["a"]))
    let model = model(.search(query: "lamp"))

    await model.apply(ProductCriteria(categoryIDs: (1...25).map { "c\($0)" }))

    #expect(
      try sent().last?.filter.categoryIds.count == catalogProductFilterCategoryIdsMaxItems)
  }

  @Test func mapsProductsAndSkipsUnreadableAmounts() async throws {
    var full = product("full")
    full.compareAtMinPrice = money(150)
    full.ratingAverage = 4.5
    full.reviewCount = 3
    full.store.name = "shop"
    full.coverImage.uriTemplate = "https://img.test/{preset}"
    full.availability = .outOfStock
    var unknown = product("unknown")
    unknown.availability = .UNRECOGNIZED(99)
    unknown.store.name = ""
    var unpriced = product("unpriced")
    unpriced.clearMinPrice()
    var badCompare = product("bad-compare")
    badCompare.compareAtMinPrice = money(1, "XXX")
    var orphanMaximum = product("orphan-maximum")
    orphanMaximum.compareAtMaxPrice = money(200)
    var response = Hawkr_Catalog_V1alpha1_SearchProductsResponse()
    response.products = [full, unknown, unpriced, badCompare, orphanMaximum, product("")]
    server.on(search, .message(response))
    let model = model()

    await model.load()

    let products = try #require(content(model)?.products)
    #expect(products.map(\.id) == ["full", "unknown", "orphan-maximum"])
    #expect(products[0].compareAtMinPrice?.minorUnits == 150)
    #expect(products[0].compareAtMaxPrice == nil)
    #expect(products[0].ratingAverage == 4.5)
    #expect(products[0].reviewCount == 3)
    #expect(products[0].storeName == "shop")
    #expect(products[0].coverImage?.uriTemplate == "https://img.test/{preset}")
    #expect(products[0].unavailableText == "已售完")
    #expect(products[1].ratingAverage == nil)
    #expect(products[1].storeName == nil)
    #expect(products[1].coverImage == nil)
    #expect(products[1].unavailableText == nil)
    #expect(products[2].compareAtMinPrice == nil)
    #expect(products[2].compareAtMaxPrice == nil)
  }
}
