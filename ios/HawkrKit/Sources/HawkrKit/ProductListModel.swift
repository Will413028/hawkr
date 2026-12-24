import Observation

@MainActor
@Observable
public final class ProductListModel {
  public enum Paging: Equatable, Sendable {
    case more
    case loading
    case failed
    case end
  }

  public struct Content: Equatable, Sendable {
    public fileprivate(set) var products: [ProductSummary]
    public fileprivate(set) var total: ProductTotal
    public fileprivate(set) var paging: Paging
  }

  public enum State: Equatable, Sendable {
    case loading
    case loaded(Content)
    case empty
    case failed
  }

  public let source: ProductSource
  public private(set) var criteria: ProductCriteria
  public private(set) var state = State.loading
  public private(set) var priceCurrencyCode: String?
  let client: HawkrClient
  private var generation = 0
  private var isReloading = false
  private var nextPageToken: String?

  public init(source: ProductSource, client: HawkrClient) {
    self.source = source
    self.client = client
    criteria = ProductCriteria(sort: source.defaultSort)
  }

  public func loadIfNeeded() async {
    guard state == .loading, !isReloading else { return }
    await load()
  }

  public func load() async {
    generation += 1
    let current = generation
    isReloading = true
    if case .loaded(var content) = state {
      if content.paging == .loading {
        content.paging = .more
        state = .loaded(content)
      }
    } else {
      state = .loading
    }
    do {
      let page = try await fetch(after: nil, in: current)
      guard current == generation else { return }
      show(page)
    } catch {
      guard current == generation else { return }
      if !Task.isCancelled, case .loading = state { state = .failed }
    }
    isReloading = false
  }

  public func apply(_ next: ProductCriteria) async {
    let next = source.normalized(next)
    guard source.isRefinable, next != criteria else { return }
    criteria = next
    state = .loading
    await load()
  }

  public func loadNextPage() async {
    guard !isReloading, case .loaded(var content) = state,
      content.paging == .more || content.paging == .failed
    else { return }
    let current = generation
    content.paging = .loading
    state = .loaded(content)
    do {
      if let token = nextPageToken {
        do {
          let known = Set(content.products.map(\.id))
          let page = try await fetch(after: token, excluding: known, in: current)
          guard current == generation else { return }
          append(page)
          return
        } catch let error as HawkrError where error.isInvalidArgument {
          guard current == generation else { return }
          nextPageToken = nil
        }
      }
      let page = try await fetch(after: nil, in: current)
      guard current == generation else { return }
      show(page)
    } catch {
      guard current == generation, case .loaded(var latest) = state else { return }
      latest.paging = Task.isCancelled ? .more : .failed
      state = .loaded(latest)
    }
  }

  private func fetch(
    after token: String?, excluding known: Set<String> = [], in current: Int
  ) async throws -> ProductPage {
    var token = token
    while true {
      let page = try await request(token)
      if page.nextPageToken == nil || page.products.contains(where: { !known.contains($0.id) }) {
        return page
      }
      guard current == generation else { throw CancellationError() }
      try Task.checkCancellation()
      token = page.nextPageToken
    }
  }

  private func request(_ token: String?) async throws -> ProductPage {
    if case .collection(let id, _) = source {
      return try await client.collectionProducts(id: id, pageToken: token)
    }
    guard let query = source.query(criteria) else { throw CancellationError() }
    return try await client.products(query, pageToken: token)
  }

  private func show(_ page: ProductPage) {
    adopt(page)
    var seen = Set<String>()
    let products = page.products.filter { seen.insert($0.id).inserted }
    state =
      products.isEmpty
      ? .empty
      : .loaded(Content(products: products, total: page.total, paging: paging(page)))
  }

  private func append(_ page: ProductPage) {
    guard case .loaded(var content) = state else { return }
    adopt(page)
    var seen = Set(content.products.map(\.id))
    content.products += page.products.filter { seen.insert($0.id).inserted }
    content.total = page.total
    content.paging = paging(page)
    state = .loaded(content)
  }

  private func adopt(_ page: ProductPage) {
    nextPageToken = page.nextPageToken
    priceCurrencyCode = page.priceCurrencyCode ?? priceCurrencyCode
  }

  private func paging(_ page: ProductPage) -> Paging {
    page.nextPageToken == nil ? .end : .more
  }
}
