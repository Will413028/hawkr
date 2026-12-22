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

  public var id: Int { position }

  public init(position: Int, kind: Kind, title: String) {
    self.position = position
    self.kind = kind
    self.title = title
  }
}
