import Foundation
import SwiftUI
import Testing

@testable import HawkrKit

private final class Events: Sendable {
  let stream: AsyncStream<String>
  private let continuation: AsyncStream<String>.Continuation

  init() {
    (stream, continuation) = AsyncStream.makeStream()
  }

  func record(_ event: String) {
    continuation.yield(event)
  }

  func wait(for expected: String) async {
    for await event in stream where event == expected {
      return
    }
  }
}

private func suspendingLoader(_ events: Events) -> ImageLoader {
  ImageLoader { url in
    events.record("requested \(url.path())")
    do {
      try await Task.sleep(for: .seconds(3600))
    } catch {
      events.record("cancelled \(url.path())")
      throw error
    }
    return Data()
  }
}

private func uniqueTemplate() -> (ImageTemplate, String) {
  let name = UUID().uuidString
  return (ImageTemplate(uriTemplate: "https://img.hawkr.test/{preset}/\(name)"), name)
}

@Suite struct RemoteImagePrefetcherTests {
  @Test(.timeLimit(.minutes(1))) func loadsThePresetFromItsLoader() async {
    let events = Events()
    let (template, name) = uniqueTemplate()
    let prefetcher = RemoteImagePrefetcher(loader: suspendingLoader(events))

    prefetcher.start([template], preset: .card)

    await events.wait(for: "requested /card/\(name)")
    prefetcher.stop()
  }

  @Test(.timeLimit(.minutes(1))) func stoppingAnImageCancelsItsLoad() async {
    let events = Events()
    let (template, name) = uniqueTemplate()
    let prefetcher = RemoteImagePrefetcher(loader: suspendingLoader(events))
    prefetcher.start([template], preset: .card)
    await events.wait(for: "requested /card/\(name)")

    prefetcher.stop([template], preset: .card)

    await events.wait(for: "cancelled /card/\(name)")
  }

  @Test(.timeLimit(.minutes(1))) func stoppingEverythingCancelsTheLoads() async {
    let events = Events()
    let (template, name) = uniqueTemplate()
    let prefetcher = RemoteImagePrefetcher(loader: suspendingLoader(events))
    prefetcher.start([template], preset: .thumb)
    await events.wait(for: "requested /thumb/\(name)")

    prefetcher.stop()

    await events.wait(for: "cancelled /thumb/\(name)")
  }
}

#if os(macOS)
  import AppKit

  @MainActor
  private final class Host {
    private let window = NSWindow(
      contentRect: NSRect(x: 0, y: 0, width: 100, height: 100),
      styleMask: [.borderless], backing: .buffered, defer: false)
    private let hosting = NSHostingView(rootView: AnyView(EmptyView()))

    init() {
      window.isReleasedWhenClosed = false
      window.contentView = hosting
      window.orderBack(nil)
    }

    func show(_ view: some View) {
      hosting.rootView = AnyView(view)
      hosting.layoutSubtreeIfNeeded()
    }

    func close() {
      window.close()
    }
  }

  @MainActor
  private func remoteImage(
    _ template: ImageTemplate, preset: ImagePreset, loader: ImageLoader, events: Events
  ) -> some View {
    RemoteImage(template, preset: preset, contentMode: .fit) {
      Color.gray.onAppear { events.record("loading \(preset.rawValue)") }
    } failure: {
      Color.red.onAppear { events.record("failure \(preset.rawValue)") }
    }
    .environment(\.imageLoader, loader)
  }

  @MainActor
  @Suite struct RemoteImageViewTests {
    @Test(.timeLimit(.minutes(1))) func loadsFromTheEnvironmentAndCancelsWhenItLeaves() async {
      let events = Events()
      let (template, name) = uniqueTemplate()
      let host = Host()
      defer { host.close() }

      host.show(
        remoteImage(template, preset: .card, loader: suspendingLoader(events), events: events))
      await events.wait(for: "requested /card/\(name)")
      host.show(EmptyView())

      await events.wait(for: "cancelled /card/\(name)")
    }

    @Test(.timeLimit(.minutes(1))) func showsTheCallersFailureContent() async {
      let events = Events()
      let (template, _) = uniqueTemplate()
      let host = Host()
      defer { host.close() }

      host.show(
        remoteImage(
          template, preset: .card, loader: ImageLoader { _ in throw MissingValue() },
          events: events))

      await events.wait(for: "failure card")
    }

    @Test(.timeLimit(.minutes(1))) func startsOverWhenThePresetChanges() async throws {
      let events = Events()
      let (template, name) = uniqueTemplate()
      let data = try pngData(width: 4, height: 4)
      let loader = ImageLoader { url in
        events.record("requested \(url.path())")
        if url.path().hasPrefix("/thumb/") {
          try await Task.sleep(for: .seconds(3600))
        }
        return data
      }
      let host = Host()
      defer { host.close() }
      host.show(remoteImage(template, preset: .card, loader: loader, events: events))
      await events.wait(for: "requested /card/\(name)")

      host.show(remoteImage(template, preset: .thumb, loader: loader, events: events))

      await events.wait(for: "loading thumb")
    }
  }
#endif
