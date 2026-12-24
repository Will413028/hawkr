import SwiftUI

public struct EmptyStateView: View {
  private let title: LocalizedStringResource
  private let systemImage: String
  private let message: LocalizedStringResource?

  public init(
    _ title: LocalizedStringResource,
    systemImage: String,
    message: LocalizedStringResource? = nil
  ) {
    self.title = title
    self.systemImage = systemImage
    self.message = message
  }

  public var body: some View {
    ContentUnavailableView {
      Label(title, systemImage: systemImage)
    } description: {
      if let message {
        Text(message)
          .foregroundStyle(Color.secondaryText)
      }
    }
  }
}

public struct FailedStateView: View {
  private let title: LocalizedStringResource
  private let systemImage: String
  private let message: LocalizedStringResource?
  private let retryTitle: LocalizedStringResource
  private let retry: () -> Void

  public init(
    _ title: LocalizedStringResource,
    systemImage: String,
    message: LocalizedStringResource? = nil,
    retryTitle: LocalizedStringResource,
    retry: @escaping () -> Void
  ) {
    self.title = title
    self.systemImage = systemImage
    self.message = message
    self.retryTitle = retryTitle
    self.retry = retry
  }

  public var body: some View {
    ContentUnavailableView {
      Label(title, systemImage: systemImage)
    } description: {
      if let message {
        Text(message)
          .foregroundStyle(Color.secondaryText)
      }
    } actions: {
      Button(retryTitle, action: retry)
        .buttonStyle(.primary)
    }
  }
}

private struct EmptyStateSample: View {
  var body: some View {
    EmptyStateView("Nothing here", systemImage: "tray", message: "Items appear here.")
  }
}

private struct FailedStateSample: View {
  var body: some View {
    FailedStateView(
      "Cannot load", systemImage: "exclamationmark.triangle",
      message: "Check the network connection.", retryTitle: "Retry"
    ) {}
  }
}

#Preview("Empty") {
  EmptyStateSample()
}

#Preview("Empty, AX5") {
  EmptyStateSample()
    .environment(\.dynamicTypeSize, .accessibility5)
}

#Preview("Failed") {
  FailedStateSample()
}

#Preview("Failed, AX5") {
  FailedStateSample()
    .environment(\.dynamicTypeSize, .accessibility5)
}
