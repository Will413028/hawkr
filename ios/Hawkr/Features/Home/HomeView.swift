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
    case .loaded(let blocks):
      List(blocks) { block in
        Text(verbatim: block.title)
      }
    case .empty:
      ContentUnavailableView(.homeEmpty, systemImage: "tray")
    case .failed:
      ContentUnavailableView {
        Label(.homeError, systemImage: "exclamationmark.triangle")
      } actions: {
        Button(.homeRetry) {
          Task {
            await model.load()
          }
        }
      }
    }
  }
}
