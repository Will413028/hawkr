import Connect
import Foundation
import HawkrAPI
import HawkrUIText
import Testing

@testable import HawkrKit

private let suggestions = "SuggestProductNames"
private let trending = "SuggestTrendingHashtags"

private func names(_ names: [String]) -> HTTPResponse {
  var response = Hawkr_Catalog_V1alpha1_SuggestProductNamesResponse()
  response.names = names
  return .message(response)
}

private func emptyDefaults() -> UserDefaults {
  let suite = "hawkr-tests-\(UUID().uuidString)"
  let defaults = UserDefaults(suiteName: suite)!
  defaults.removePersistentDomain(forName: suite)
  return defaults
}

@MainActor
@Suite(.timeLimit(.minutes(1))) struct SearchModelTests {
  private let server = TestServer()
  private let sleeps = Gate()
  private let defaults = emptyDefaults()

  private func model(
    sleep: @escaping @Sendable (Duration) async throws -> Void = { _ in }
  ) -> SearchModel {
    SearchModel(client: server.client, recent: RecentSearches(defaults: defaults), sleep: sleep)
  }

  private func shown(_ model: SearchModel) -> [String]? {
    if case .suggesting(let names) = model.phase { names } else { nil }
  }

  private func isIdle(_ model: SearchModel) -> Bool {
    if case .idle = model.phase { true } else { false }
  }

  private func results(_ model: SearchModel) -> ProductListModel? {
    if case .results(let list) = model.phase { list } else { nil }
  }

  private func queries() throws -> [String] {
    try server.requests(suggestions, as: Hawkr_Catalog_V1alpha1_SuggestProductNamesRequest.self)
      .map(\.query)
  }

  @Test func suggestsOnceForConsecutiveTrimmedInput() async throws {
    server.on(suggestions, names(["lamp stand", ""]))
    let sleeps = sleeps
    let model = model(sleep: { _ in await sleeps.wait() })

    model.update(text: "la", isComposing: false)
    model.update(text: " lamp ", isComposing: false)
    await sleeps.reached(2)
    sleeps.open(0)
    sleeps.open(1)
    await model.suggestionTask?.value

    #expect(try queries() == ["lamp"])
    #expect(shown(model) == ["lamp stand"])
  }

  @Test func waitsForTheInputMethodToFinishComposing() async throws {
    server.on(suggestions, names(["x"]))
    let model = model()

    model.update(text: "ㄉ", isComposing: true)
    await model.suggestionTask?.value
    #expect(server.count(suggestions) == 0)
    model.update(text: "燈", isComposing: false)
    await model.suggestionTask?.value

    #expect(try queries() == ["燈"])
  }

  @Test func limitsTheQueryLength() async throws {
    server.on(suggestions, names([]))
    let model = model()

    model.update(text: String(repeating: "燈", count: 120), isComposing: false)
    await model.suggestionTask?.value

    #expect(
      try queries().map(\.unicodeScalars.count) == [catalogSearchProductsRequestQueryMaxRunes])
    #expect(model.text.unicodeScalars.count == catalogSearchProductsRequestQueryMaxRunes)
  }

  @Test func dropsSuggestionsOfEarlierInput() async {
    server.hold(suggestions)
    let model = model()

    model.update(text: "a", isComposing: false)
    let first = model.suggestionTask
    await server.reached(suggestions, 1)
    model.update(text: "ab", isComposing: false)
    await server.reached(suggestions, 2)
    server.release(suggestions, 1, names(["new"]))
    await model.suggestionTask?.value
    server.release(suggestions, 0, names(["old"]))
    await first?.value

    #expect(shown(model) == ["new"])
  }

  @Test func showsNothingWhenSuggestionsFail() async {
    server.on(suggestions, names(["a"]), .failed())
    let model = model()
    model.update(text: "a", isComposing: false)
    await model.suggestionTask?.value

    model.update(text: "ab", isComposing: false)
    await model.suggestionTask?.value

    #expect(shown(model) == [])
  }

  @Test func returnsToTheStartWhenCleared() async {
    server.on(suggestions, names(["a"]))
    let model = model()
    model.update(text: "a", isComposing: false)
    await model.suggestionTask?.value

    model.update(text: "  ", isComposing: false)

    #expect(isIdle(model))
  }

  @Test func opensTheResultsAndRemembersTheQuery() async {
    let model = model()

    model.submit("  lamp ")
    model.update(text: "lamp ", isComposing: false)

    #expect(results(model)?.source == .search(query: "lamp"))
    #expect(model.recent.items == ["lamp"])
    #expect(model.text == "lamp ")
  }

  @Test func ignoresABlankSubmission() {
    let model = model()

    model.submit("   ")

    #expect(isIdle(model))
    #expect(model.recent.items.isEmpty)
  }

  @Test func showsTrendingHashtagsAndHidesThemOnFailure() async {
    var response = Hawkr_Catalog_V1alpha1_SuggestTrendingHashtagsResponse()
    var tag = Hawkr_Catalog_V1alpha1_HashtagCount()
    tag.name = "camp"
    response.hashtags = [tag, .init()]
    server.on(trending, .failed(), .message(response))
    let model = model()

    await model.loadTrending()
    #expect(model.trending.isEmpty)
    await model.loadTrending()

    #expect(model.trending == [HashtagSummary(name: "camp", display: "camp")])
  }

  @Test func keepsTheTenNewestDistinctSearches() {
    let recent = RecentSearches(defaults: defaults)

    for index in 1...12 { recent.add("q\(index)") }
    recent.add("q5")
    recent.add(" ")

    #expect(recent.items == ["q5", "q12", "q11", "q10", "q9", "q8", "q7", "q6", "q4", "q3"])
    #expect(RecentSearches(defaults: defaults).items == recent.items)
  }

  @Test func removesOneOrAllSearches() {
    let recent = RecentSearches(defaults: defaults)
    recent.add("a")
    recent.add("b")

    recent.remove("a")
    #expect(RecentSearches(defaults: defaults).items == ["b"])
    recent.removeAll()

    #expect(RecentSearches(defaults: defaults).items.isEmpty)
  }
}
