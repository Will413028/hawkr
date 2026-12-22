import HawkrKit
import SwiftUI

struct HomeView: View {
  let model: HomeModel

  var body: some View {
    NavigationStack {
      content
        .navigationTitle("home.title")
    }
    .task {
      await model.load()
    }
  }

  @ViewBuilder
  private var content: some View {
    switch model.state {
    case .loading:
      ProgressView("home.loading")
    case .loaded(let blocks):
      List(blocks) { block in
        Text(verbatim: block.title)
      }
    case .empty:
      ContentUnavailableView("home.empty", systemImage: "tray")
    case .failed:
      ContentUnavailableView {
        Label("home.error", systemImage: "exclamationmark.triangle")
      } actions: {
        Button("home.retry") {
          Task {
            await model.load()
          }
        }
      }
    }
  }
}
