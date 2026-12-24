import HawkrDesign
import HawkrKit
import SwiftUI

struct AccountView: View {
  let auth: AuthModel
  let settings: LoginSettings

  @State private var showsLogin = false
  @State private var confirmsSignOut = false

  var body: some View {
    NavigationStack {
      List {
        header
        if case .suspended(let suspension, _) = auth.state {
          SuspensionSection(suspension: suspension)
        }
        about
        if showsSignOut {
          signOut
        }
      }
      .contentMargins(.bottom, DesignTokens.Spacing.space6, for: .scrollContent)
      .navigationTitle(.accountTitle)
      .sheet(isPresented: $showsLogin, onDismiss: auth.cancelSignIn) {
        LoginSheet(auth: auth, settings: settings)
      }
      .onChange(of: auth.state) { _, state in
        if state != .guest { showsLogin = false }
      }
    }
  }

  private var showsSignOut: Bool {
    switch auth.state {
    case .signedIn, .suspended, .unavailable: true
    case .guest, .restoring: false
    }
  }

  @ViewBuilder
  private var header: some View {
    switch auth.state {
    case .guest:
      Section {
        VStack(alignment: .leading, spacing: DesignTokens.Spacing.space3) {
          Text(.accountSignInHeading).font(.title3.bold())
          Text(.accountGuestMessage)
            .foregroundStyle(Color.secondaryText)
          Button {
            showsLogin = true
          } label: {
            Text(.accountSignIn).frame(maxWidth: .infinity)
          }
          .buttonStyle(.primary)
        }
        .padding(.vertical, DesignTokens.Spacing.space2)
      }
    case .restoring:
      Section {
        ProfileRow(name: String(localized: .commonLoading), avatar: nil)
          .redacted(reason: .placeholder)
          .accessibilityElement(children: .ignore)
          .accessibilityLabel(Text(.commonLoading))
      }
    case .unavailable:
      Section {
        VStack(alignment: .leading, spacing: DesignTokens.Spacing.space3) {
          Label(.accountUnavailable, systemImage: "wifi.exclamationmark").font(.headline)
          Text(.accountStillSignedIn)
            .foregroundStyle(Color.secondaryText)
          Button(.commonRetry) {
            Task { await auth.restore() }
          }
          .buttonStyle(.bordered)
        }
        .padding(.vertical, DesignTokens.Spacing.space2)
      }
    case .signedIn(let profile):
      Section {
        ProfileRow(name: profile.displayName, avatar: profile.avatar)
      }
    case .suspended(_, let profile):
      if let profile {
        Section {
          ProfileRow(name: profile.displayName, avatar: profile.avatar)
        }
      }
    }
  }

  private var about: some View {
    Section {
      if let url = settings.termsURL {
        BrowserLink(title: .accountTerms, url: url)
      }
      if let url = settings.privacyURL {
        BrowserLink(title: .accountPrivacy, url: url)
      }
    } header: {
      Text(.accountAbout)
        .foregroundStyle(Color.secondaryText)
    } footer: {
      Text(.accountVersion(version))
        .foregroundStyle(Color.secondaryText)
    }
  }

  private var version: String {
    Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
  }

  private var signOut: some View {
    Section {
      Button {
        confirmsSignOut = true
      } label: {
        HStack {
          Text(.accountSignOut)
            .foregroundStyle(Color.primary)
          if auth.isSigningOut {
            Spacer()
            ProgressView()
          }
        }
      }
      .disabled(auth.isSigningOut)
      .confirmationDialog(
        .accountSignOutConfirm, isPresented: $confirmsSignOut, titleVisibility: .visible
      ) {
        Button(.accountSignOut, role: .destructive) {
          Task { await auth.signOut() }
        }
        Button(.commonCancel, role: .cancel) {}
      }
    } footer: {
      if auth.signOutFailed {
        Label(.accountSignOutFailed, systemImage: "exclamationmark.circle")
          .foregroundStyle(Color.primary)
      }
    }
  }
}

private struct ProfileRow: View {
  let name: String
  let avatar: ImageTemplate?

  @ScaledMetric(relativeTo: .title3) private var size: CGFloat = 56

  var body: some View {
    HStack(spacing: DesignTokens.Spacing.space3) {
      picture
        .frame(width: min(size, 96), height: min(size, 96))
        .clipShape(.circle)
        .accessibilityHidden(true)
      Text(name).font(.title3.bold())
    }
    .padding(.vertical, DesignTokens.Spacing.space2)
  }

  @ViewBuilder
  private var picture: some View {
    if let avatar {
      RemoteImage(avatar, preset: .avatar, contentMode: .fill) {
        placeholder
      } failure: {
        placeholder
      }
    } else {
      placeholder
    }
  }

  private var placeholder: some View {
    Image(systemName: "person.crop.circle.fill")
      .resizable()
      .foregroundStyle(Color.brand)
  }
}

private struct SuspensionSection: View {
  let suspension: Suspension

  var body: some View {
    Section {
      VStack(alignment: .leading, spacing: DesignTokens.Spacing.space2) {
        Label {
          Text(.accountSuspended)
        } icon: {
          Image(systemName: "exclamationmark.octagon.fill")
            .foregroundStyle(.red)
        }
        .labelStyle(.inline)
        .font(.headline)
        Text(.accountSuspensionNote)
      }
      .padding(.vertical, DesignTokens.Spacing.space2)
      if suspension.category != nil || suspension.reason != nil {
        detail(
          .accountSuspensionDate,
          TaipeiTime.date(
            suspension.suspendedAt, locale: Locale(identifier: AppConfiguration.language)))
        if let category = suspension.category {
          detail(.accountSuspensionCategory, category)
        }
        if let reason = suspension.reason {
          detail(.accountSuspensionReason, reason)
        }
      }
    }
  }

  private func detail(_ title: LocalizedStringResource, _ value: String) -> some View {
    VStack(alignment: .leading, spacing: DesignTokens.Spacing.space1) {
      Text(title)
      Text(value)
        .foregroundStyle(Color.secondaryText)
    }
    .accessibilityElement(children: .combine)
  }
}

private struct BrowserLink: View {
  let title: LocalizedStringResource
  let url: URL

  var body: some View {
    Link(destination: url) {
      HStack {
        Text(title)
          .foregroundStyle(Color.primary)
        Spacer()
        Image(systemName: "arrow.up.right")
          .font(.footnote)
          .foregroundStyle(Color.secondaryText)
          .accessibilityHidden(true)
      }
    }
    .accessibilityHint(Text(.accountOpensBrowser))
  }
}
