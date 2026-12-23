internal import NukeUI
import SwiftUI

public struct RemoteImage<Loading: View, Failure: View>: View {
  @Environment(\.imageLoader) private var loader

  private let url: URL?
  private let contentMode: ContentMode
  private let label: Text?
  private let loading: () -> Loading
  private let failure: () -> Failure

  public init(
    _ image: ImageTemplate,
    preset: ImagePreset,
    contentMode: ContentMode,
    label: Text? = nil,
    @ViewBuilder loading: @escaping () -> Loading,
    @ViewBuilder failure: @escaping () -> Failure
  ) {
    url = image.url(preset)
    self.contentMode = contentMode
    self.label = label
    self.loading = loading
    self.failure = failure
  }

  public var body: some View {
    LazyImage(request: url.map { loader.request(for: $0) }) { state in
      if let image = state.image {
        described(image.resizable().aspectRatio(contentMode: contentMode))
      } else if state.error != nil {
        failure()
      } else {
        loading()
      }
    }
    .pipeline(loader.pipeline)
    .id(url)
  }

  @ViewBuilder
  private func described(_ image: some View) -> some View {
    if let label {
      image.accessibilityLabel(label)
    } else {
      image.accessibilityHidden(true)
    }
  }
}

extension EnvironmentValues {
  @Entry public var imageLoader = ImageLoader.shared
}
