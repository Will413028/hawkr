import HawkrDesign
import HawkrKit
import SwiftUI

struct HashtagChips: View {
  let hashtags: [HashtagSummary]
  let select: (HashtagSummary) -> Void

  var body: some View {
    FlowLayout {
      ForEach(hashtags, id: \.self) { hashtag in
        Button {
          select(hashtag)
        } label: {
          Text(verbatim: "#\(hashtag.display)")
            .font(.subheadline)
            .foregroundStyle(Color.primary)
            .padding(.horizontal, DesignTokens.Spacing.space3)
            .padding(.vertical, DesignTokens.Spacing.space2)
            .frame(minWidth: 44, minHeight: 44)
            .background(.fill.secondary, in: .capsule)
            .contentShape(.capsule)
        }
        .buttonStyle(.plain)
      }
    }
    .accessibilityElement(children: .contain)
  }
}
