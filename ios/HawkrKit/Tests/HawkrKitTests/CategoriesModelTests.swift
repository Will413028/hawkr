import Testing

@testable import HawkrKit

private let categories = "ListCategories"

@MainActor
@Suite struct CategoriesModelTests {
  private let server = TestServer()

  private func model() -> CategoriesModel {
    CategoriesModel(client: server.client)
  }

  @Test func showsTheTreeAndKeepsItWhenARefreshFails() async {
    server.on(
      categories, categoryList([category("a", [category("b")]), category("")]), .failed())
    let model = model()
    #expect(model.state == .loading)

    await model.load()
    await model.load()

    #expect(
      model.state
        == .loaded([
          ProductCategory(
            id: "a", name: "name-a", children: [ProductCategory(id: "b", name: "name-b")])
        ]))
  }

  @Test func isEmptyWithoutCategories() async {
    server.on(categories, categoryList([]))
    let model = model()

    await model.load()

    #expect(model.state == .empty)
  }

  @Test func failsAndRecoversOnRetry() async {
    server.on(categories, .failed(), categoryList([category("a")]))
    let model = model()

    await model.load()
    #expect(model.state == .failed)
    await model.load()

    #expect(model.state == .loaded([ProductCategory(id: "a", name: "name-a")]))
  }

  @Test func keepsLoadingWhenTheTaskIsCancelled() async {
    server.on(categories, .failed())
    let model = model()

    let task = Task { await model.load() }
    task.cancel()
    await task.value

    #expect(model.state == .loading)
  }
}
