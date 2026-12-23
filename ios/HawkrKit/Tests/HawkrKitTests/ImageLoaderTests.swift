import CoreGraphics
import Foundation
import Nuke
import SwiftUI
import Testing

@testable import HawkrKit

private func stubbedLoader() -> ImageLoader {
  let configuration = ImageLoader.sessionConfiguration()
  configuration.protocolClasses = [StubImageProtocol.self]
  configuration.urlCache = nil
  return ImageLoader(sessionConfiguration: configuration)
}

private func pixelSize(_ loader: ImageLoader, _ url: URL) async throws -> CGSize {
  let image = try await loader.pipeline.image(for: loader.request(for: url))
  #if os(macOS)
    let pixels = try #require(image.cgImage(forProposedRect: nil, context: nil, hints: nil))
  #else
    let pixels = try #require(image.cgImage)
  #endif
  return CGSize(width: pixels.width, height: pixels.height)
}

private let acceptedTypes = "image/avif,image/webp,image/*;q=0.8"

@Suite struct ImageLoaderTests {
  @Test func asksForAvifAndWebp() async throws {
    let url = StubImageProtocol.stub(body: try pngData(width: 4, height: 4))

    _ = try await pixelSize(stubbedLoader(), url)

    #expect(
      StubImageProtocol.requests(for: url).map { $0.value(forHTTPHeaderField: "Accept") }
        == [acceptedTypes])
  }

  @Test func keepsNoCookiesOrCredentials() {
    let configuration = ImageLoader.sessionConfiguration()

    #expect(!configuration.httpShouldSetCookies)
    #expect(configuration.httpCookieAcceptPolicy == .never)
    #expect(configuration.httpCookieStorage == nil)
    #expect(configuration.urlCredentialStorage == nil)
  }

  @Test func theSharedLoaderUsesTheseSettingsAndTheDiskCache() throws {
    let dataLoader = try #require(
      ImageLoader.shared.pipeline.configuration.dataLoader as? DataLoader)
    let configuration = dataLoader.session.configuration

    #expect(configuration.httpAdditionalHeaders?["Accept"] as? String == acceptedTypes)
    #expect(!configuration.httpShouldSetCookies)
    #expect(configuration.urlCredentialStorage == nil)
    #expect(configuration.urlCache === DataLoader.sharedUrlCache)
  }

  @Test(arguments: [
    (CGSize(width: 4096, height: 1024), CGSize(width: 2048, height: 512)),
    (CGSize(width: 4096, height: 6000), CGSize(width: 2048, height: 3000)),
  ])
  func shrinksAnImageWiderThanTheLimit(source: CGSize, expected: CGSize) async throws {
    let url = StubImageProtocol.stub(
      body: try pngData(width: Int(source.width), height: Int(source.height)))

    #expect(try await pixelSize(stubbedLoader(), url) == expected)
  }

  @Test(arguments: [CGSize(width: 40, height: 20), CGSize(width: 1280, height: 6000)])
  func keepsTheSizeOfAnImageWithinTheWidthLimit(source: CGSize) async throws {
    let url = StubImageProtocol.stub(
      body: try pngData(width: Int(source.width), height: Int(source.height)))

    #expect(try await pixelSize(stubbedLoader(), url) == source)
  }

  @Test(arguments: [404, 500])
  func failsOnANonSuccessStatus(status: Int) async throws {
    let url = StubImageProtocol.stub(status: status, body: try pngData(width: 4, height: 4))
    let loader = stubbedLoader()

    await #expect(throws: ImagePipeline.Error.self) {
      try await loader.pipeline.image(for: loader.request(for: url))
    }
  }

  @Test func loadsFromTheInjectedSource() async throws {
    let url = URL(string: "https://img.hawkr.test/\(UUID().uuidString).png")!
    let data = try pngData(width: 12, height: 8)
    let loader = ImageLoader { requested in
      guard requested == url else { throw MissingValue() }
      return data
    }

    #expect(try await pixelSize(loader, url) == CGSize(width: 12, height: 8))
  }

  @Test func anInjectedSourceDoesNotShareItsImagesWithAnotherSource() async throws {
    let url = URL(string: "https://img.hawkr.test/\(UUID().uuidString).png")!
    let first = try pngData(width: 12, height: 8)
    let second = try pngData(width: 6, height: 4)

    _ = try await pixelSize(ImageLoader { _ in first }, url)

    #expect(try await pixelSize(ImageLoader { _ in second }, url) == CGSize(width: 6, height: 4))
  }

  @Test func theEnvironmentDefaultsToTheSharedLoader() {
    #expect(EnvironmentValues().imageLoader.pipeline === ImageLoader.shared.pipeline)
  }
}
