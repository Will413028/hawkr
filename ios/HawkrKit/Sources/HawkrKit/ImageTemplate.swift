import Foundation

public struct ImageTemplate: Hashable, Sendable {
  public let uriTemplate: String

  public init(uriTemplate: String) {
    self.uriTemplate = uriTemplate
  }

  public func url(_ preset: ImagePreset) -> URL? {
    URL(
      string: uriTemplate.replacingOccurrences(of: "{preset}", with: preset.rawValue),
      encodingInvalidCharacters: false)
  }
}
