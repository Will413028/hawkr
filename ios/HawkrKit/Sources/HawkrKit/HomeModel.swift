import Observation

@MainActor
@Observable
public final class HomeModel {
  public enum State: Equatable, Sendable {
    case loading
    case loaded(HomeContent)
    case empty
    case failed
  }

  public private(set) var state = State.loading
  public private(set) var banners: [Banner] = []
  private let client: HawkrClient
  private var generation = 0

  public init(client: HawkrClient) {
    self.client = client
  }

  public func load() async {
    generation += 1
    let current = generation
    if state == .failed { state = .loading }
    async let banners: Void = loadBanners(current)
    await loadSections(current)
    await banners
  }

  private var hasContent: Bool {
    if case .loaded = state { true } else { false }
  }

  private func loadBanners(_ current: Int) async {
    guard let loaded = try? await client.banners(), current == generation else { return }
    banners = loaded
  }

  private func loadSections(_ current: Int) async {
    do {
      let feed = try await client.homeFeed()
      var stores: [StoreCard] = []
      var storesFailed = false
      if feed.blocks.contains(where: { $0.kind == .recommendedSellers }) {
        do {
          stores = try await client.recommendedStores()
        } catch {
          guard !Task.isCancelled else { return }
          storesFailed = true
        }
      }
      guard current == generation else { return }
      show(feed, stores: stores, isPartial: feed.isPartial || storesFailed)
    } catch {
      guard !Task.isCancelled, current == generation, !hasContent else { return }
      state = .failed
    }
  }

  private func show(_ feed: HomeFeed, stores: [StoreCard], isPartial: Bool) {
    let sections = feed.blocks.sorted { $0.position < $1.position }.compactMap {
      section($0, stores: stores)
    }
    if !sections.isEmpty {
      state = .loaded(HomeContent(sections: sections, isPartial: isPartial))
    } else if !isPartial {
      state = .empty
    } else if !hasContent {
      state = .failed
    }
  }

  private func section(_ block: HomeBlock, stores: [StoreCard]) -> HomeSection? {
    switch block.kind {
    case .collection:
      guard !block.products.isEmpty else { return nil }
      return .collection(
        HomeCollection(
          position: block.position, collectionID: block.collectionID, title: block.title,
          intro: block.intro, products: block.products))
    case .recommendedSellers:
      guard !stores.isEmpty else { return nil }
      return .stores(
        HomeStores(
          position: block.position, title: block.title, intro: block.intro, stores: stores))
    case .posts, .unknown:
      return nil
    }
  }
}
