import HawkrDesign
import HawkrKit
import SwiftUI

struct BannerCarousel: View {
  let banners: [Banner]
  @Environment(\.openURL) private var openURL
  @State private var popup: Popup?

  private struct Popup: Identifiable {
    let id: String
    let title: String
    let image: ImageTemplate
  }

  var body: some View {
    ScrollView(.horizontal) {
      HStack(alignment: .top, spacing: DesignTokens.Spacing.space3) {
        ForEach(banners) { banner in
          item(banner)
            .containerRelativeFrame(.horizontal)
        }
      }
      .scrollTargetLayout()
    }
    .contentMargins(.horizontal, DesignTokens.Spacing.space3, for: .scrollContent)
    .scrollTargetBehavior(.viewAligned)
    .scrollIndicators(.hidden)
    .sheet(item: $popup) { popup in
      BannerPopup(title: popup.title, image: popup.image)
    }
  }

  @ViewBuilder
  private func item(_ banner: Banner) -> some View {
    switch banner.action {
    case .url(let url):
      Button {
        openURL(url)
      } label: {
        BannerCard(banner: banner)
      }
      .buttonStyle(.plain)
    case .popup(let image):
      Button {
        popup = Popup(id: banner.id, title: banner.title, image: image)
      } label: {
        BannerCard(banner: banner)
      }
      .buttonStyle(.plain)
    case .product, .post, .none:
      BannerCard(banner: banner)
    }
  }
}

private struct BannerCard: View {
  let banner: Banner
  @Environment(\.dynamicTypeSize) private var typeSize

  var body: some View {
    Group {
      if typeSize.isAccessibilitySize {
        VStack(alignment: .leading, spacing: DesignTokens.Spacing.space2) {
          picture
          caption
        }
      } else {
        picture
          .overlay(alignment: .bottomLeading) {
            if !banner.title.isEmpty || banner.buttonText != nil {
              caption
                .padding(DesignTokens.Spacing.space3)
                .background(
                  .regularMaterial, in: .rect(cornerRadius: DesignTokens.Radius.componentCard)
                )
                .padding(DesignTokens.Spacing.space2)
            }
          }
      }
    }
    .contentShape(.rect)
    .accessibilityElement(children: .combine)
  }

  private var picture: some View {
    Color.clear
      .aspectRatio(16 / 9, contentMode: .fit)
      .overlay {
        if let image = banner.previewImage {
          RemoteImage(image, preset: .banner, contentMode: .fill) {
            ImageFill()
          } failure: {
            ImageFill(systemImage: "photo")
          }
        } else {
          ImageFill(systemImage: "photo")
        }
      }
      .clipShape(.rect(cornerRadius: DesignTokens.Radius.componentCard))
  }

  private var caption: some View {
    VStack(alignment: .leading, spacing: DesignTokens.Spacing.space2) {
      if !banner.title.isEmpty {
        Text(verbatim: banner.title)
          .font(.title3.bold())
          .foregroundStyle(Color.primary)
      }
      if let text = banner.buttonText {
        Text(verbatim: text)
          .font(.subheadline.weight(.semibold))
          .foregroundStyle(Color.primary)
          .padding(.horizontal, DesignTokens.Spacing.space3)
          .padding(.vertical, DesignTokens.Spacing.space2)
          .background(.fill.secondary, in: .capsule)
      }
    }
    .multilineTextAlignment(.leading)
  }
}

private struct BannerPopup: View {
  let title: String
  let image: ImageTemplate
  @Environment(\.dismiss) private var dismiss

  var body: some View {
    NavigationStack {
      RemoteImage(
        image, preset: .detail, contentMode: .fit,
        label: title.isEmpty ? nil : Text(verbatim: title)
      ) {
        ProgressView()
          .accessibilityLabel(Text(.commonLoading))
      } failure: {
        EmptyStateView(.commonImageError, systemImage: "photo")
      }
      .frame(maxWidth: .infinity, maxHeight: .infinity)
      .navigationTitle(Text(verbatim: title))
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button(.commonClose, systemImage: "xmark") {
            dismiss()
          }
        }
      }
    }
  }
}
