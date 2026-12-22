public struct HomeFeed: Equatable, Sendable {
  public let blocks: [HomeBlock]
  public let isPartial: Bool

  public init(blocks: [HomeBlock], isPartial: Bool) {
    self.blocks = blocks
    self.isPartial = isPartial
  }
}
