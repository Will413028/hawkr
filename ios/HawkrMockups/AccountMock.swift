import SwiftUI

enum AccountState: Hashable {
  case guest, member, loading, failed, suspended, suspendedWithoutRecord
}

enum LoginState: Hashable {
  case idle, inProgress, failed, notConfigured
}

struct AccountMock: View {
  @State private var state: AccountState
  @State private var login: Bool
  @State private var confirming = false
  private let loginState: LoginState

  init(state: AccountState, login: LoginState? = nil) {
    _state = State(initialValue: state)
    _login = State(initialValue: login != nil)
    loginState = login ?? .idle
  }

  var body: some View {
    List {
      header
      if state == .suspended || state == .suspendedWithoutRecord {
        suspension
      }
      Section {
        link("服務條款")
        link("隱私政策")
      } header: {
        Text("關於")
      } footer: {
        Text("版本 0.1.0")
      }
      if state != .guest && state != .loading {
        Section {
          Button("登出", role: .destructive) { confirming = true }
            .confirmationDialog("確定要登出嗎？", isPresented: $confirming, titleVisibility: .visible) {
              Button("登出", role: .destructive) { state = .guest }
              Button("取消", role: .cancel) {}
            }
        }
      }
    }
    .navigationTitle("我的")
    .sheet(isPresented: $login) {
      LoginMock(state: loginState) {
        login = false
        state = .member
      }
    }
  }

  @ViewBuilder
  private var header: some View {
    switch state {
    case .guest:
      Section {
        VStack(alignment: .leading, spacing: 14) {
          Text("登入 Hawkr").font(.title3.bold())
          Text("不登入也能瀏覽與搜尋商品。")
            .foregroundStyle(Color.secondaryText)
          Button {
            login = true
          } label: {
            Text("登入／註冊").frame(maxWidth: .infinity)
          }
          .buttonStyle(BrandButtonStyle())
        }
        .padding(.vertical, 8)
      }
    case .failed:
      Section {
        VStack(alignment: .leading, spacing: 12) {
          Label("暫時讀不到帳號資料", systemImage: "wifi.exclamationmark").font(.headline)
          Text("你仍是登入狀態。").foregroundStyle(Color.secondaryText)
          Button("重試") { state = .member }.buttonStyle(.bordered)
        }
        .padding(.vertical, 8)
      }
    case .loading: profile.redacted(reason: .placeholder)
    default: profile
    }
  }

  private var profile: some View {
    Section {
      HStack(spacing: 14) {
        Image(systemName: "person.crop.circle.fill")
          .font(.system(size: 56))
          .foregroundStyle(Color.brand)
          .accessibilityHidden(true)
        Text("林小日").font(.title3.bold())
      }
      .padding(.vertical, 6)
    }
  }

  private var suspension: some View {
    Section {
      VStack(alignment: .leading, spacing: 6) {
        Label("帳號已停權", systemImage: "exclamationmark.octagon.fill")
          .font(.headline)
          .foregroundStyle(.red)
        Text("停權期間可以瀏覽，無法下單、留言、按讚、追蹤或修改資料。")
      }
      .padding(.vertical, 6)
      if state == .suspended {
        LabeledContent("停權日期", value: "2026年12月20日")
        LabeledContent("類別", value: "詐欺或操縱交易")
        VStack(alignment: .leading, spacing: 4) {
          Text("說明")
          Text("多筆訂單由同一人控制的帳號互相下單與評價。")
            .foregroundStyle(Color.secondaryText)
        }
      }
    }
  }

  private func link(_ title: String) -> some View {
    Button {
    } label: {
      HStack {
        Text(title).foregroundStyle(Color.primary)
        Spacer()
        Image(systemName: "arrow.up.right")
          .font(.footnote)
          .foregroundStyle(Color.secondaryText)
          .accessibilityHidden(true)
      }
    }
    .accessibilityHint("以瀏覽器開啟")
  }
}

struct LoginMock: View {
  @Environment(\.dismiss) private var dismiss
  let state: LoginState
  let done: () -> Void

  var body: some View {
    NavigationStack {
      ScrollView {
        VStack(spacing: 24) {
          BrandMark().frame(width: 96)
          VStack(spacing: 8) {
            Text("登入 Hawkr").font(.title.bold())
            Text("第一次使用會自動建立帳號。")
              .foregroundStyle(Color.secondaryText)
          }
          .multilineTextAlignment(.center)
          if state == .failed {
            message("登入失敗，請稍後再試")
          }
          if state == .notConfigured {
            message("登入服務尚未設定")
          }
          VStack(spacing: 12) {
            provider("使用 Google 繼續", badge: "G", busy: state == .inProgress)
            provider("使用 LINE 繼續", badge: "L", busy: false)
          }
          .disabled(state == .inProgress || state == .notConfigured)
          Text("繼續代表你同意[服務條款](https://example.com)與[隱私政策](https://example.com)。")
            .font(.footnote)
            .foregroundStyle(Color.secondaryText)
            .tint(Color.brand)
            .multilineTextAlignment(.center)
        }
        .padding(24)
      }
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("關閉", systemImage: "xmark") { dismiss() }
        }
      }
    }
  }

  private func message(_ text: String) -> some View {
    Label(text, systemImage: "exclamationmark.circle")
      .font(.subheadline.weight(.semibold))
      .padding(14)
      .frame(maxWidth: .infinity)
      .background(Color.brandSoft, in: .rect(cornerRadius: 14))
  }

  private func provider(_ title: String, badge: String, busy: Bool) -> some View {
    Button(action: done) {
      HStack(spacing: 12) {
        if busy {
          ProgressView()
        } else {
          Text(badge)
            .font(.system(size: 16, weight: .semibold))
            .frame(width: 28, height: 28)
            .overlay { Circle().stroke(.secondary) }
            .accessibilityHidden(true)
        }
        Text(title).font(.headline)
      }
      .frame(maxWidth: .infinity, minHeight: 52)
      .overlay { Capsule().stroke(Color(.separator)) }
      .contentShape(.capsule)
    }
    .buttonStyle(.plain)
    .opacity(state == .notConfigured ? 0.4 : 1)
  }
}
