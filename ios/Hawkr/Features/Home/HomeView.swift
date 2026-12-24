import HawkrDesign
import HawkrKit
import SwiftUI

struct HomeView: View {
  let model: HomeModel

  var body: some View {
    NavigationStack {
      content
        .navigationTitle(.homeTitle)
    }
    .task {
      await model.load()
    }
  }

  @ViewBuilder
  private var content: some View {
    switch model.state {
    case .loading:
      ProgressView(.homeLoading)
    case .loaded(let content):
      List(content.sections) { section in
        Text(verbatim: section.title)
      }
    case .empty:
      EmptyStateView(.homeEmpty, systemImage: "tray")
    case .failed:
      FailedStateView(
        .homeError, systemImage: "exclamationmark.triangle", retryTitle: .homeRetry
      ) {
        Task {
          await model.load()
        }
      }
    }
  }
}
