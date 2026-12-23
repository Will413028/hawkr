import CoreGraphics
import Foundation
import ImageIO
import UniformTypeIdentifiers

func pngData(width: Int, height: Int) throws -> Data {
  let context = try unwrap(
    CGContext(
      data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: 0,
      space: CGColorSpaceCreateDeviceRGB(),
      bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue))
  context.setFillColor(red: 1, green: 0, blue: 0, alpha: 1)
  context.fill(CGRect(x: 0, y: 0, width: width, height: height))
  let data = NSMutableData()
  let destination = try unwrap(
    CGImageDestinationCreateWithData(data, UTType.png.identifier as CFString, 1, nil))
  CGImageDestinationAddImage(destination, try unwrap(context.makeImage()), nil)
  guard CGImageDestinationFinalize(destination) else { throw MissingValue() }
  return data as Data
}

struct MissingValue: Error {}

private func unwrap<Value>(_ value: Value?) throws -> Value {
  guard let value else { throw MissingValue() }
  return value
}

final class StubImageProtocol: URLProtocol, @unchecked Sendable {
  struct Response {
    let status: Int
    let body: Data
  }

  private static let lock = NSLock()
  nonisolated(unsafe) private static var responses: [URL: Response] = [:]
  nonisolated(unsafe) private static var received: [URL: [URLRequest]] = [:]

  static func stub(status: Int = 200, body: Data) -> URL {
    let url = URL(string: "https://img.hawkr.test/\(UUID().uuidString).png")!
    lock.withLock { responses[url] = Response(status: status, body: body) }
    return url
  }

  static func requests(for url: URL) -> [URLRequest] {
    lock.withLock { received[url] ?? [] }
  }

  override static func canInit(with request: URLRequest) -> Bool { true }

  override static func canonicalRequest(for request: URLRequest) -> URLRequest { request }

  override func startLoading() {
    guard let url = request.url else { return }
    let response = Self.lock.withLock {
      Self.received[url, default: []].append(request)
      return Self.responses[url]
    }
    guard let response else {
      client?.urlProtocol(self, didFailWithError: URLError(.unsupportedURL))
      return
    }
    let head = HTTPURLResponse(
      url: url, statusCode: response.status, httpVersion: "HTTP/1.1",
      headerFields: ["Content-Type": "image/png"])!
    client?.urlProtocol(self, didReceive: head, cacheStoragePolicy: .notAllowed)
    client?.urlProtocol(self, didLoad: response.body)
    client?.urlProtocolDidFinishLoading(self)
  }

  override func stopLoading() {}
}
