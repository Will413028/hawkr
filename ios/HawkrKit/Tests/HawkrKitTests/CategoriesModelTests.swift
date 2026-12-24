import Testing

@testable import HawkrKit

private let categories = "ListCategories"

@MainActor
@Suite(.timeLimit(.minutes(1))) struct CategoriesModelTests {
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

  @Test func staysEmptyWhileReloadingAndShowsNewCategories() async {
    server.on(categories, categoryList([]))
    let model = model()
    await model.load()
    server.hold(categories)

    let reload = Task { await model.load() }
    await server.reached(categories, 2)
    #expect(model.state == .empty)
    server.release(categories, 0, categoryList([category("a")]))
    await reload.value

    #expect(model.state == .loaded([ProductCategory(id: "a", name: "name-a")]))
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
