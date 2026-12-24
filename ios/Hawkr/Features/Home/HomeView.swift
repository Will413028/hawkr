import HawkrDesign
import HawkrKit
import SwiftUI

struct HomeView: View {
  let model: HomeModel
  let client: HawkrClient

  var body: some View {
    NavigationStack {
      content
        .navigationTitle(.homeTitle)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
          ToolbarItem(placement: .principal) {
            HStack(spacing: DesignTokens.Spacing.space1) {
              Image(.hawkrMark)
                .resizable()
                .scaledToFit()
                .frame(width: 30, height: 30)
                .accessibilityHidden(true)
              Text(verbatim: "Hawkr")
                .font(.headline)
            }
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isHeader)
          }
        }
        .routeDestinations(client: client)
    }
    .task {
      if model.state == .loading {
        await model.load()
      }
    }
  }

  @ViewBuilder
  private var content: some View {
    switch model.state {
    case .loading:
      ScrollView {
        ProductGridPlaceholder(.commonLoading)
          .padding(DesignTokens.Spacing.space3)
      }
    case .loaded(let content):
      feed(content)
    case .empty:
      notice {
        EmptyStateView(.homeEmpty, systemImage: "bag", message: .homeEmptyMessage)
      }
      .refreshable {
        await model.load()
      }
    case .failed:
      notice {
        FailedStateView(
          .homeError, systemImage: "exclamationmark.triangle", message: .commonErrorMessage,
          retryTitle: .commonRetry
        ) {
          Task {
            await model.load()
          }
        }
      }
    }
  }

  private func notice(@ViewBuilder _ message: () -> some View) -> some View {
    ScrollView {
      VStack(spacing: DesignTokens.Spacing.space6) {
        if !model.banners.isEmpty {
          BannerCarousel(banners: model.banners)
        }
        message()
      }
      .padding(.vertical, DesignTokens.Spacing.space3)
    }
    .defaultScrollAnchor(model.banners.isEmpty ? .center : .top, for: .alignment)
  }

  private func feed(_ content: HomeContent) -> some View {
    ScrollView {
      LazyVStack(alignment: .leading, spacing: DesignTokens.Spacing.space6) {
        if !model.banners.isEmpty {
          BannerCarousel(banners: model.banners)
        }
        ForEach(content.sections) { section in
          switch section {
          case .collection(let collection):
            CollectionRow(collection: collection)
          case .stores(let stores):
            StoreRow(stores: stores)
          }
        }
        if content.isPartial {
          partialNotice
        }
      }
      .padding(.vertical, DesignTokens.Spacing.space3)
    }
    .refreshable {
      await model.load()
    }
  }

  private var partialNotice: some View {
    VStack(spacing: DesignTokens.Spacing.space3) {
      Text(.homePartial)
        .foregroundStyle(Color.secondaryText)
        .multilineTextAlignment(.center)
      Button(.homeReload) {
        Task {
          await model.load()
        }
      }
      .buttonStyle(.bordered)
      .controlSize(.large)
    }
    .frame(maxWidth: .infinity)
    .padding(.horizontal, DesignTokens.Spacing.space3)
  }
}
