import Foundation

public struct Banner: Equatable, Sendable, Identifiable {
  public enum Action: Equatable, Sendable {
    case popup(ImageTemplate)
    case url(URL)
    case product(id: String)
    case post
    case none
  }

  public let id: String
  public let title: String
  public let buttonText: String?
  public let previewImage: ImageTemplate?
  public let action: Action
}
