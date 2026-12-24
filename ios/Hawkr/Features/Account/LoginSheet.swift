import HawkrDesign
import HawkrKit
import SwiftUI

struct LoginSheet: View {
  let auth: AuthModel
  let settings: LoginSettings

  @Environment(\.dismiss) private var dismiss
  @State private var attempted = false

  private var isConfigured: Bool {
    LoginProvider.allCases.contains(where: auth.isConfigured)
  }

  var body: some View {
    NavigationStack {
      ScrollView {
        VStack(spacing: DesignTokens.Spacing.space6) {
          Image(.brandMark)
            .resizable()
            .scaledToFit()
            .frame(width: 96)
            .accessibilityHidden(true)
          VStack(spacing: DesignTokens.Spacing.space2) {
            Text(.accountSignInHeading)
              .font(.title.bold())
              .accessibilityAddTraits(.isHeader)
            Text(.loginSubtitle)
              .foregroundStyle(Color.secondaryText)
          }
          .multilineTextAlignment(.center)
          failure
          if !isConfigured {
            message(String(localized: .loginNotConfigured))
          }
          VStack(spacing: DesignTokens.Spacing.space3) {
            button(.google, title: .loginGoogle)
            button(.line, title: .loginLine)
          }
          Text(consent)
            .font(.footnote)
            .foregroundStyle(Color.secondaryText)
            .tint(.brand)
            .multilineTextAlignment(.center)
        }
        .padding(DesignTokens.Spacing.space6)
        .frame(maxWidth: .infinity)
      }
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button(.commonClose, systemImage: "xmark") {
            auth.cancelSignIn()
            dismiss()
          }
        }
      }
    }
  }

  @ViewBuilder
  private var failure: some View {
    if attempted, let failure = auth.signInFailure {
      switch failure {
      case .provider: message(String(localized: .loginFailed))
      case .storage: message(String(localized: .loginStorageFailed))
      case .request(let text): message(text ?? String(localized: .loginFailed))
      }
    }
  }

  private func message(_ text: String) -> some View {
    Label(text, systemImage: "exclamationmark.circle")
      .font(.subheadline.weight(.semibold))
      .padding(DesignTokens.Spacing.space3)
      .frame(maxWidth: .infinity)
      .background(Color.brandSubtle, in: .rect(cornerRadius: DesignTokens.Spacing.space3))
  }

  private func button(_ provider: LoginProvider, title: LocalizedStringResource) -> some View {
    let enabled = auth.isConfigured(provider) && auth.signingIn == nil
    return Button {
      attempted = true
      Task { await auth.signIn(with: provider) }
    } label: {
      HStack(spacing: DesignTokens.Spacing.space3) {
        if auth.signingIn == provider {
          ProgressView()
        }
        Text(title)
          .font(.buttonLabel)
          .multilineTextAlignment(.center)
      }
      .padding(.horizontal, DesignTokens.Spacing.space6)
      .padding(.vertical, DesignTokens.Spacing.space3)
      .frame(maxWidth: .infinity, minHeight: 52)
      .overlay { Capsule().stroke(Color(.separator)) }
      .contentShape(.capsule)
    }
    .buttonStyle(.plain)
    .disabled(!enabled)
    .opacity(auth.isConfigured(provider) ? 1 : 0.4)
  }

  private var consent: AttributedString {
    var text = AttributedString(String(localized: .loginConsent))
    let links: [(LocalizedStringResource, URL?)] = [
      (.accountTerms, settings.termsURL), (.accountPrivacy, settings.privacyURL),
    ]
    for (title, url) in links {
      if let url, let range = text.range(of: String(localized: title)) {
        text[range].link = url
        text[range].underlineStyle = .single
      }
    }
    return text
  }
}
