import XCTest

final class AccessibilityUITests: XCTestCase {
  private static let largestSize = "UICTContentSizeCategoryAccessibilityXXXL"

  override func setUp() {
    continueAfterFailure = false
  }

  @MainActor
  private func launch() -> XCUIApplication {
    let app = XCUIApplication.launchedWithFixedResponses(contentSize: Self.largestSize)
    XCTAssertTrue(
      app.element(containing: FixedResponses.collectionTitle).waitForExistence(timeout: 30))
    return app
  }

  @MainActor
  private func openSearch(_ app: XCUIApplication) -> XCUIElement {
    app.tabBars.buttons["搜尋"].tap()
    let field = app.searchFields.firstMatch
    XCTAssertTrue(field.waitForExistence(timeout: 10))
    XCTAssertTrue(app.element(containing: "fixed-tag").waitForExistence(timeout: 10))
    return field
  }

  @MainActor
  private func openResults(_ app: XCUIApplication) {
    let field = openSearch(app)
    field.tap()
    field.typeText("lamp\n")
    XCTAssertTrue(
      app.element(containing: FixedResponses.searchProduct).waitForExistence(timeout: 10))
  }

  @MainActor
  func testHome() throws {
    let app = launch()

    try app.performAccessibilityAudit()
  }

  @MainActor
  func testCategories() throws {
    let app = launch()
    app.tabBars.buttons["分類"].tap()
    XCTAssertTrue(app.element(containing: "fixed-category").waitForExistence(timeout: 10))

    try app.performAccessibilityAudit()
  }

  @MainActor
  func testProductList() throws {
    let app = launch()
    app.tabBars.buttons["分類"].tap()
    let category = app.element(containing: "fixed-category")
    XCTAssertTrue(category.waitForExistence(timeout: 10))
    category.tap()
    XCTAssertTrue(
      app.element(containing: FixedResponses.searchProduct).waitForExistence(timeout: 10))

    try app.performAccessibilityAudit()
  }

  @MainActor
  func testFilterSheet() throws {
    let app = launch()
    openResults(app)
    app.buttons["篩選"].tap()
    XCTAssertTrue(app.buttons["顯示 1 件商品"].waitForExistence(timeout: 10))

    try app.performAccessibilityAudit()
  }

  @MainActor
  func testSearchStart() throws {
    let app = launch()
    _ = openSearch(app)
    XCTAssertTrue(app.element(containing: FixedResponses.recentSearch).exists)

    try app.performAccessibilityAudit()
  }

  @MainActor
  func testSearchResults() throws {
    let app = launch()
    openResults(app)

    try app.performAccessibilityAudit()
  }
}
