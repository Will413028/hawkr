internal import Nuke

public final class RemoteImagePrefetcher: Sendable {
  private let loader: ImageLoader
  private let prefetcher: ImagePrefetcher

  public init(loader: ImageLoader = .shared) {
    self.loader = loader
    prefetcher = ImagePrefetcher(pipeline: loader.pipeline)
  }

  public func start(_ images: [ImageTemplate], preset: ImagePreset) {
    prefetcher.startPrefetching(with: requests(images, preset: preset))
  }

  public func stop(_ images: [ImageTemplate], preset: ImagePreset) {
    prefetcher.stopPrefetching(with: requests(images, preset: preset))
  }

  public func stop() {
    prefetcher.stopPrefetching()
  }

  private func requests(_ images: [ImageTemplate], preset: ImagePreset) -> [ImageRequest] {
    images.compactMap { $0.url(preset) }.map { loader.request(for: $0) }
  }
}
