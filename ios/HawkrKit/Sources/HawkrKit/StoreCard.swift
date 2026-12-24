public struct StoreCard: Equatable, Sendable, Identifiable {
  public let id: String
  public let storeCode: String
  public let name: String?
  public let logo: ImageTemplate?
  public let ratingAverage: Double?
  public let reviewCount: Int?
  public let followerCount: Int?
}
