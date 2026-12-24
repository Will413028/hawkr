import HawkrDesign
import HawkrKit
import SwiftUI

struct SearchNoResultsView: View {
  let query: String
  let model: SearchModel
  let categories: CategoriesModel
  let selectHashtag: (HashtagSummary) -> Void
  let selectCategory: (ProductCategory) -> Void

  var body: some View {
    List {
      VStack(alignment: .leading, spacing: DesignTokens.Spacing.space2) {
        Text(.searchNoResults(query))
          .font(.title3.bold())
        Text(.searchNoResultsMessage)
          .foregroundStyle(Color.secondaryText)
      }
      .listRowSeparator(.hidden)
      if !model.trending.isEmpty {
        TrendingSection(hashtags: model.trending, select: selectHashtag)
      }
      if case .loaded(let items) = categories.state {
        Section {
          ForEach(items) { category in
            Button {
              selectCategory(category)
            } label: {
              Text(verbatim: category.name)
                .foregroundStyle(Color.primary)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .contentShape(.rect)
            }
          }
        } header: {
          Text(.categoriesTitle)
            .foregroundStyle(Color.secondaryText)
        }
      }
    }
    .listStyle(.plain)
    .task {
      await model.loadTrending()
    }
    .task {
      if case .loaded = categories.state { return }
      await categories.load()
    }
  }
}
