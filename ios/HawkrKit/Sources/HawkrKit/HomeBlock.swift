public struct HomeBlock: Equatable, Sendable, Identifiable {
  public enum Kind: Equatable, Sendable {
    case collection
    case recommendedSellers
    case posts
    case unknown
  }

  public let position: Int
  public let kind: Kind
  public let title: String
  public let intro: String
  public let collectionID: String?
  public let products: [ProductSummary]

  public var id: Int { position }

  public init(
    position: Int, kind: Kind, title: String, intro: String = "", collectionID: String? = nil,
    products: [ProductSummary] = []
  ) {
    self.position = position
    self.kind = kind
    self.title = title
    self.intro = intro
    self.collectionID = collectionID
    self.products = products
  }
}
