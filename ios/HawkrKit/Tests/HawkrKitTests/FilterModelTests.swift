import Foundation
import HawkrAPI
import HawkrUIText
import Testing

@testable import HawkrKit

private let options = "GetProductFilterOptions"
private let search = "SearchProducts"
private let shoes = ProductCategory(
  id: "shoes", name: "Shoes",
  children: [
    ProductCategory(id: "boots", name: "Boots"),
    ProductCategory(id: "sandals", name: "Sandals"),
  ])

@MainActor
@Suite(.timeLimit(.minutes(1))) struct FilterModelTests {
  private let server = TestServer()
  private let sleeps = Gate()

  private func list(_ source: ProductSource = .category(shoes)) async -> ProductListModel {
    server.on(search, productPage(["a"]))
    let list = ProductListModel(source: source, client: server.client)
    await list.load()
    return list
  }

  private func model(_ list: ProductListModel) -> FilterModel {
    FilterModel(list: list, sleep: { _ in })
  }

  private func sent() throws -> [Hawkr_Catalog_V1alpha1_GetProductFilterOptionsRequest] {
    try server.requests(
      options, as: Hawkr_Catalog_V1alpha1_GetProductFilterOptionsRequest.self)
  }

  @Test func countsTheSubcategoriesWhenOpened() async throws {
    server.on(options, filterOptions(["boots": 4], total: 4, onSale: 2))
    let model = model(await list())

    await model.open()

    #expect(try sent().map(\.filter.categoryIds) == [["shoes"]])
    #expect(model.resultCount == .exact(4))
    #expect(model.options?.onSaleCount == 2)
    #expect(model.options?.minPrice?.minorUnits == 190)
    #expect(model.options?.maxPrice?.minorUnits == 3980)
    #expect(model.categoryRows.map(\.count) == [4, 0])
    #expect(model.categoryRows.map(\.isEnabled) == [true, false])
  }

  @Test func keepsASelectedCategoryWithoutProductsRemovable() async {
    server.on(options, filterOptions(["boots": 4]))
    let model = model(await list())
    await model.open()

    model.toggleCategory("sandals")
    await model.recountTask?.value

    #expect(model.categoryRows[1].isSelected)
    #expect(model.categoryRows[1].isEnabled)
    model.toggleCategory("sandals")
    #expect(model.draft.categoryIDs.isEmpty)
  }

  @Test func sumsTheLeavesUnderEachTopCategoryWhenSearching() async throws {
    server.on(
      "ListCategories",
      categoryList([
        category("shoes", [category("boots"), category("sandals")]),
        category("bags", [category("totes")]),
      ]))
    server.on(options, filterOptions(["boots": 4, "sandals": 3], total: 7, lowerBound: true))
    let model = model(await list(.search(query: "lamp")))

    await model.open()

    #expect(model.categoryRows.map(\.name) == ["name-shoes", "name-bags"])
    #expect(model.categoryRows.map(\.count) == [7, 0])
    #expect(model.resultCount == .moreThan(7))
    #expect(try sent().map(\.query) == ["lamp"])
  }

  @Test func recountsOnceForConsecutiveChanges() async throws {
    server.on(options, filterOptions(total: 9))
    let sleeps = sleeps
    let model = FilterModel(list: await list(), sleep: { _ in await sleeps.wait() })

    model.draft.onSaleOnly = true
    model.draft.minPrice = "1"
    model.draft.minPrice = "12"
    #expect(model.resultCount == nil)
    await sleeps.reached(3)
    sleeps.open(0)
    sleeps.open(1)
    sleeps.open(2)
    await model.recountTask?.value

    #expect(try sent().map(\.filter.priceMin) == [12])
    #expect(try sent().map(\.filter.onSale) == [true])
    #expect(model.resultCount == .exact(9))
  }

  @Test func dropsTheCountOfAnEarlierDraft() async throws {
    server.hold(options)
    let model = model(await list())

    model.draft.onSaleOnly = true
    let first = model.recountTask
    await server.reached(options, 1)
    model.draft.minPrice = "5"
    await server.reached(options, 2)
    server.release(options, 1, filterOptions(total: 2))
    await model.recountTask?.value
    server.release(options, 0, filterOptions(total: 1))
    await first?.value

    #expect(model.resultCount == .exact(2))
  }

  @Test func hidesTheCountWhileRecounting() async {
    server.on(options, filterOptions(["boots": 4], total: 4))
    let model = model(await list())
    await model.open()
    server.hold(options)

    model.draft.onSaleOnly = true

    #expect(model.resultCount == nil)
    #expect(model.canApply)
    await server.reached(options, 2)
    server.release(options, 0, filterOptions(total: 1))
    await model.recountTask?.value
    #expect(model.resultCount == .exact(1))
  }

  @Test func staysApplicableWhenTheOptionsCannotBeRead() async throws {
    server.on(options, filterOptions(["boots": 4], total: 4), .failed())
    let list = await list()
    let model = model(list)
    await model.open()

    model.draft.onSaleOnly = true
    await model.recountTask?.value

    #expect(model.options == nil)
    #expect(model.resultCount == nil)
    #expect(model.categoryRows.map(\.count) == [nil, nil])
    #expect(model.categoryRows.map(\.isEnabled) == [true, true])
    #expect(model.canApply)
    await model.apply()
    #expect(list.criteria.onSaleOnly)
  }

  @Test(arguments: [("20", "10"), ("x", ""), ("", "-1"), ("9223372036854775808", "")])
  func rejectsAnInvalidPriceWithoutARequest(minimum: String, maximum: String) async {
    let list = await list()
    let model = model(list)

    model.draft = FilterDraft(minPrice: minimum, maxPrice: maximum)
    await model.recountTask?.value
    await model.apply()

    #expect(!model.canApply)
    #expect(model.resultCount == nil)
    #expect(server.count(options) == 0)
    #expect(server.count(search) == 1)
  }

  @Test(
    arguments: [
      ("20", "10", FilterPriceError.inverted),
      ("x", "", .unreadable),
      ("", "-1", .unreadable),
      ("20", "1.5", .unreadable),
      ("9223372036854775808", "", .unreadable),
    ])
  func namesWhyAPriceIsInvalid(minimum: String, maximum: String, error: FilterPriceError) async {
    let model = model(await list())

    model.draft = FilterDraft(minPrice: minimum, maxPrice: maximum)

    #expect(model.priceError == error)
  }

  @Test(arguments: [("", ""), ("10", ""), ("", "10"), ("10", "10"), ("10", "20")])
  func reportsNoErrorForAUsablePrice(minimum: String, maximum: String) async {
    let model = model(await list())

    model.draft = FilterDraft(minPrice: minimum, maxPrice: maximum)

    #expect(model.priceError == nil)
    #expect(model.canApply)
  }

  @Test func doesNotBlameTheInputWhileTheCurrencyIsUnknown() {
    let list = ProductListModel(source: .category(shoes), client: server.client)
    let model = model(list)

    model.draft = FilterDraft(minPrice: "10", maxPrice: "20")

    #expect(model.priceError == nil)
    #expect(!model.canApply)
  }

  @Test func countsAPriceTypedBeforeTheCurrencyIsKnown() async throws {
    server.on(options, filterOptions(["boots": 4], total: 4), filterOptions(total: 1))
    let model = model(ProductListModel(source: .category(shoes), client: server.client))

    model.draft.minPrice = "200"
    await model.recountTask?.value

    #expect(try sent().map(\.filter.hasPriceMin) == [false, true])
    #expect(try sent().last?.filter.priceMin == 200)
    #expect(model.canApply)
    #expect(model.resultCount == .exact(1))
    #expect(!model.isPriceUnavailable)
  }

  @Test func reportsAnUnavailablePriceWhenTheCurrencyCannotBeRead() async {
    server.on(options, .failed(), filterOptions(total: 1))
    let model = model(ProductListModel(source: .category(shoes), client: server.client))

    model.draft.minPrice = "200"
    #expect(!model.isPriceUnavailable)
    await model.recountTask?.value
    #expect(model.isPriceUnavailable)
    model.draft.minPrice = "300"
    await model.recountTask?.value

    #expect(model.canApply)
    #expect(!model.isPriceUnavailable)
  }

  @Test func rejectsAPriceThatOverflowsTheMinorUnit() {
    #expect(Money(majorUnits: .max, currencyCode: "USD") == nil)
  }

  @Test func writesBackOnlyWhenApplied() async throws {
    server.on(options, filterOptions())
    let list = await list()
    await list.apply(ProductCriteria(sort: .sales))
    let model = model(list)

    model.draft.categoryIDs = ["boots"]
    model.draft.maxPrice = " 300 "
    await model.recountTask?.value
    #expect(list.criteria == ProductCriteria(sort: .sales))
    await model.apply()

    let request = try #require(
      try server.requests(search, as: Hawkr_Catalog_V1alpha1_SearchProductsRequest.self).last)
    #expect(request.filter.categoryIds == ["boots"])
    #expect(request.filter.priceMax == 300)
    #expect(request.sort == .sales)
    #expect(self.model(list).draft == FilterDraft(categoryIDs: ["boots"], maxPrice: "300"))
  }

  @Test func clearsTheDraft() async {
    server.on(options, filterOptions())
    let model = model(await list())
    model.draft = FilterDraft(categoryIDs: ["boots"], minPrice: "1", onSaleOnly: true)

    model.clear()

    #expect(model.draft == FilterDraft())
  }

  @Test func stopsAddingCategoriesAtTheLimit() async {
    server.on(
      "ListCategories", categoryList((1...21).map { category("c\($0)") }))
    server.on(
      options, filterOptions(Dictionary(uniqueKeysWithValues: (1...21).map { ("c\($0)", 1) })))
    let model = model(await list(.search(query: "lamp")))
    await model.open()

    for index in 1...21 { model.toggleCategory("c\(index)") }

    #expect(model.draft.categoryIDs.count == catalogProductFilterCategoryIdsMaxItems)
    #expect(model.categoryRows.last?.isEnabled == false)
    #expect(model.categoryRows.first?.isEnabled == true)
  }
}
