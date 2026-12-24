import HawkrDesign
import HawkrKit
import SwiftUI

struct SearchStartView: View {
  let model: SearchModel
  let submit: (String) -> Void
  let selectHashtag: (HashtagSummary) -> Void

  var body: some View {
    List {
      if !model.recent.items.isEmpty {
        Section {
          ForEach(model.recent.items, id: \.self) { query in
            Button {
              submit(query)
            } label: {
              Label {
                Text(verbatim: query)
                  .foregroundStyle(Color.primary)
                  .fixedSize(horizontal: false, vertical: true)
              } icon: {
                Image(systemName: "clock")
                  .accessibilityHidden(true)
              }
              .frame(minHeight: 44)
            }
            .swipeActions {
              Button(.searchRemoveRecent, role: .destructive) {
                model.recent.remove(query)
              }
            }
          }
        } header: {
          HStack {
            Text(.searchRecent)
              .foregroundStyle(Color.secondaryText)
            Spacer()
            Button {
              model.recent.removeAll()
            } label: {
              Text(.listClearAll)
                .frame(minWidth: 44, minHeight: 44)
                .contentShape(.rect)
            }
            .font(.subheadline)
          }
        }
      }
      if !model.trending.isEmpty {
        TrendingSection(hashtags: model.trending, select: selectHashtag)
      }
    }
    .listStyle(.plain)
    .task {
      await model.loadTrending()
    }
  }
}

struct TrendingSection: View {
  let hashtags: [HashtagSummary]
  let select: (HashtagSummary) -> Void

  var body: some View {
    Section {
      HashtagChips(hashtags: hashtags, select: select)
        .listRowSeparator(.hidden)
    } header: {
      Text(.searchTrending)
        .foregroundStyle(Color.secondaryText)
    }
  }
}
