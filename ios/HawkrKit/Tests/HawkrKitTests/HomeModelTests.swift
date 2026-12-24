import Connect
import Foundation
import HawkrAPI
import Testing

@testable import HawkrKit

private let blocks = "ListHomeBlocks"
private let banners = "ListLiveBanners"
private let sellers = "SuggestRecommendedSellers"

private func collectionBlock(_ position: Int32, _ title: String)
  -> Hawkr_Discovery_V1alpha1_HomeBlock
{
  var result = block(position, .collection, title)
  result.products = [product("p-\(title)")]
  return result
}

private func home(_ blocks: [Hawkr_Discovery_V1alpha1_HomeBlock], partial: Bool = false)
  -> HTTPResponse
{
  .message(response(blocks, partial: partial))
}

private func sellerList(_ ids: [String]) -> HTTPResponse {
  var response = Hawkr_Discovery_V1alpha1_SuggestRecommendedSellersResponse()
  response.sellers = ids.map { id in
    var seller = Hawkr_Discovery_V1alpha1_RecommendedSeller()
    seller.store.id = id
    return seller
  }
  return .message(response)
}

private func bannerList(_ banners: [Hawkr_Content_V1alpha1_Banner]) -> HTTPResponse {
  var response = Hawkr_Content_V1alpha1_ListLiveBannersResponse()
  response.banners = banners
  return .message(response)
}

private func banner(
  _ id: String, _ kind: Hawkr_Content_V1alpha1_BannerAction.OneOf_Kind?
) -> Hawkr_Content_V1alpha1_Banner {
  var banner = Hawkr_Content_V1alpha1_Banner()
  banner.id = id
  banner.action.kind = kind
  return banner
}

@MainActor
@Suite(.timeLimit(.minutes(1))) struct HomeModelTests {
  private let server = TestServer()

  private func model() -> HomeModel {
    HomeModel(client: server.client)
  }

  private func content(_ model: HomeModel) -> HomeContent? {
    if case .loaded(let content) = model.state { content } else { nil }
  }

  private func titles(_ model: HomeModel) -> [String]? {
    content(model)?.sections.map(\.title)
  }

  @Test func startsLoading() {
    #expect(model().state == .loading)
  }

  @Test func showsOnlyCollectionBlocks() async {
    server.on(
      blocks,
      home([
        collectionBlock(5, "second"),
        block(2, .recommendedSellers, "sellers"),
        block(3, .posts, "posts"),
        block(4, .UNRECOGNIZED(99), "future"),
        collectionBlock(1, "first"),
        block(6, .collection, "without-products"),
      ]))
    server.on(sellers, sellerList([]))
    let model = model()

    await model.load()

    #expect(titles(model) == ["first", "second"])
    #expect(content(model)?.isPartial == false)
  }

  @Test func mixesCollectionsAndStoresInPositionOrder() async {
    var first = collectionBlock(1, "first")
    first.collectionID = "c1"
    first.intro = "intro"
    server.on(
      blocks,
      home([
        collectionBlock(3, "third"), block(2, .recommendedSellers, "sellers"), first,
        block(4, .posts, "posts"),
      ]))
    server.on(sellers, sellerList(["s1", ""]))
    let model = model()

    await model.load()

    #expect(titles(model) == ["first", "sellers", "third"])
    guard case .collection(let collection) = content(model)?.sections.first,
      case .stores(let stores) = content(model)?.sections[1]
    else {
      Issue.record("unexpected sections")
      return
    }
    #expect(collection.collectionID == "c1")
    #expect(collection.intro == "intro")
    #expect(collection.products.map(\.id) == ["p-first"])
    #expect(stores.stores.map(\.id) == ["s1"])
    #expect(stores.stores.first?.followerCount == nil)
    #expect(stores.stores.first?.reviewCount == nil)
    #expect(stores.stores.first?.ratingAverage == nil)
    #expect(stores.stores.first?.name == nil)
    #expect(stores.stores.first?.logo == nil)
  }

  @Test func readsStoresOnlyForARecommendedSellersBlock() async {
    server.on(blocks, home([collectionBlock(1, "first")]))

    await model().load()

    #expect(server.count(sellers) == 0)
  }

  @Test func marksTheContentPartialWhenStoresCannotBeRead() async {
    server.on(
      blocks, home([collectionBlock(1, "first"), block(2, .recommendedSellers, "sellers")]))
    server.on(sellers, .failed())
    let model = model()

    await model.load()

    #expect(titles(model) == ["first"])
    #expect(content(model)?.isPartial == true)
  }

  @Test func isEmptyWithoutCollectionBlocks() async {
    server.on(blocks, home([block(1, .posts, "posts")]))
    let model = model()

    await model.load()

    #expect(model.state == .empty)
  }

  @Test func staysEmptyWhileReloadingAndShowsNewSections() async {
    server.on(blocks, home([]))
    let model = model()
    await model.load()
    server.hold(blocks)

    let reload = Task { await model.load() }
    await server.reached(blocks, 2)
    #expect(model.state == .empty)
    server.release(blocks, 0, home([collectionBlock(1, "first")]))
    await reload.value

    #expect(titles(model) == ["first"])
  }

  @Test func failsWhenAPartialResponseHasNoCollectionBlocks() async {
    server.on(blocks, home([block(1, .posts, "posts")], partial: true))
    let model = model()

    await model.load()

    #expect(model.state == .failed)
  }

  @Test func showsTheCollectionBlocksOfAPartialResponse() async {
    server.on(blocks, home([collectionBlock(1, "first")], partial: true))
    let model = model()

    await model.load()

    #expect(titles(model) == ["first"])
    #expect(content(model)?.isPartial == true)
  }

  @Test func failsWhenTheServerReturnsAnErrorAndRecovers() async {
    server.on(blocks, .failed(), home([collectionBlock(1, "first")]))
    let model = model()

    await model.load()
    #expect(model.state == .failed)
    await model.load()

    #expect(titles(model) == ["first"])
  }

  @Test func keepsTheContentWhenARefreshFails() async {
    server.on(
      blocks, home([collectionBlock(1, "first")]), .failed(), home([], partial: true))
    let model = model()
    await model.load()

    await model.load()
    #expect(titles(model) == ["first"])
    await model.load()

    #expect(titles(model) == ["first"])
  }

  @Test func showsBannersWithTheirActions() async {
    var popup = banner("popup", .popup(.init()))
    popup.popupImage.uriTemplate = "https://img.test/{preset}"
    server.on(blocks, home([]))
    server.on(
      banners,
      bannerList([
        popup,
        banner("popup-without-image", .popup(.init())),
        banner("https", .url("https://hawkr.test/a")),
        banner("script", .url("javascript:alert(1)")),
        banner("empty-url", .url("")),
        banner("product", .productID("p1")),
        banner("empty-product", .productID("")),
        banner("post", .postID("x")),
        banner("unset", nil),
      ]))
    let model = model()

    await model.load()

    #expect(
      model.banners.map(\.action) == [
        .popup(ImageTemplate(uriTemplate: "https://img.test/{preset}")),
        .none,
        .url(URL(string: "https://hawkr.test/a")!),
        .none,
        .none,
        .product(id: "p1"),
        .none,
        .post,
        .none,
      ])
    #expect(model.banners.first?.buttonText == nil)
  }

  @Test func showsTheBlocksWhenBannersCannotBeRead() async {
    server.on(blocks, home([collectionBlock(1, "first")]))
    server.on(banners, .failed())
    let model = model()

    await model.load()

    #expect(model.banners.isEmpty)
    #expect(titles(model) == ["first"])
  }

  @Test func keepsLoadingWhenTheTaskIsCancelled() async {
    server.on(blocks, .failed())
    let model = model()

    let task = Task {
      await model.load()
    }
    task.cancel()
    await task.value

    #expect(model.state == .loading)
  }
}
