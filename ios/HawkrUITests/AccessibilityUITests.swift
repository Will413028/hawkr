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
  private func audit(_ app: XCUIApplication) throws {
    var issues: [String] = []
    try app.performAccessibilityAudit { issue in
      let element = issue.element.map { "\($0.elementType.rawValue) \($0.label) \($0.frame)" }
      issues.append(
        "\(issue.compactDescription): \(issue.detailedDescription) \(element ?? "unknown element")")
      return true
    }
    if !issues.isEmpty {
      let screenshot = XCTAttachment(screenshot: app.screenshot())
      screenshot.lifetime = .keepAlways
      add(screenshot)
    }
    XCTAssertEqual(issues, [])
  }

  @MainActor
  func testHome() throws {
    let app = launch()

    try audit(app)
  }

  @MainActor
  func testCategories() throws {
    let app = launch()
    app.tabBars.buttons["分類"].tap()
    XCTAssertTrue(app.element(containing: "fixed-category").waitForExistence(timeout: 10))

    try audit(app)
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

    try audit(app)
  }

  @MainActor
  func testFilterSheet() throws {
    let app = launch()
    openResults(app)
    app.buttons["篩選"].tap()
    XCTAssertTrue(app.buttons["顯示 1 件商品"].waitForExistence(timeout: 10))

    try audit(app)
  }

  @MainActor
  func testSearchStart() throws {
    let app = launch()
    _ = openSearch(app)
    XCTAssertTrue(app.element(containing: FixedResponses.recentSearch).exists)

    try audit(app)
  }

  @MainActor
  func testSearchResults() throws {
    let app = launch()
    openResults(app)

    try audit(app)
  }
}
