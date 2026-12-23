import Foundation
internal import Nuke

public struct ImageLoader: Sendable {
  public static let shared = ImageLoader(sessionConfiguration: ImageLoader.sessionConfiguration())

  private static let widthLimitInPixels: CGFloat = 2048

  let pipeline: ImagePipeline

  public init(data: @escaping @Sendable (URL) async throws -> Data) {
    var configuration = ImagePipeline.Configuration(dataLoader: SourceDataLoader(data: data))
    configuration.imageCache = nil
    pipeline = ImagePipeline(configuration: configuration)
  }

  init(sessionConfiguration: URLSessionConfiguration) {
    pipeline = ImagePipeline(
      configuration: ImagePipeline.Configuration(
        dataLoader: DataLoader(configuration: sessionConfiguration)))
  }

  static func sessionConfiguration() -> URLSessionConfiguration {
    let configuration = DataLoader.defaultConfiguration
    configuration.httpAdditionalHeaders = ["Accept": "image/avif,image/webp,image/*;q=0.8"]
    configuration.httpShouldSetCookies = false
    configuration.httpCookieAcceptPolicy = .never
    configuration.httpCookieStorage = nil
    configuration.urlCredentialStorage = nil
    return configuration
  }

  func request(for url: URL) -> ImageRequest {
    var request = ImageRequest(url: url)
    request.thumbnail = ImageRequest.ThumbnailOptions(
      size: CGSize(width: Self.widthLimitInPixels, height: 1), unit: .pixels,
      contentMode: .aspectFill)
    return request
  }
}

private struct SourceDataLoader: DataLoading {
  let data: @Sendable (URL) async throws -> Data

  func loadData(
    with request: URLRequest,
    didReceiveData: @escaping @Sendable (Data, URLResponse) -> Void,
    completion: @escaping @Sendable (Error?) -> Void
  ) -> any Nuke.Cancellable {
    let task = Task {
      do {
        guard let url = request.url else { throw URLError(.badURL) }
        let body = try await data(url)
        didReceiveData(
          body,
          URLResponse(
            url: url, mimeType: nil, expectedContentLength: body.count, textEncodingName: nil))
        completion(nil)
      } catch {
        completion(error)
      }
    }
    return TaskCancellation(task: task)
  }
}

private struct TaskCancellation: Nuke.Cancellable {
  let task: Task<Void, Never>

  func cancel() {
    task.cancel()
  }
}
