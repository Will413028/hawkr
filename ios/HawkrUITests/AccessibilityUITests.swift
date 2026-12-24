import XCTest

class AccessibilityUITests: XCTestCase {
  @MainActor class var appearance: XCUIDevice.Appearance { .light }

  private static let largestSize = "UICTContentSizeCategoryAccessibilityXXXL"

  override func setUp() {
    continueAfterFailure = false
  }

  @MainActor
  private func launch(account: FixedResponses.Account? = nil) -> XCUIApplication {
    XCUIDevice.shared.appearance = Self.appearance
    let app = XCUIApplication.launchedWithFixedResponses(
      contentSize: Self.largestSize, account: account)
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
  private func openAccount(_ app: XCUIApplication, showing text: String) {
    app.tabBars.buttons["我的"].tap()
    XCTAssertTrue(app.element(containing: text).waitForExistence(timeout: 10))
  }

  @MainActor
  private func audit(
    _ app: XCUIApplication, rows: XCUIElementQuery? = nil, bottomInset: XCUIElement? = nil,
    exceptions: Set<SystemException> = []
  ) throws {
    let audit = ScreenAudit(app, rows: rows, bottomInset: bottomInset, exceptions: exceptions)
    try audit.run()
    if !audit.issues.isEmpty {
      let screenshot = XCTAttachment(screenshot: app.screenshot())
      screenshot.lifetime = .keepAlways
      add(screenshot)
    }
    XCTAssertEqual(audit.issues, [])
  }

  @MainActor
  func testHome() throws {
    let app = launch()

    try audit(app, rows: app.scrollViews.scrollViews)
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
    let apply = app.buttons["顯示 1 件商品"]
    XCTAssertTrue(apply.waitForExistence(timeout: 10))

    try audit(app, bottomInset: apply)
  }

  @MainActor
  func testFilteredResults() throws {
    let app = launch()
    openResults(app)
    app.buttons["篩選"].tap()
    let onSale = app.switches.firstMatch
    XCTAssertTrue(onSale.waitForExistence(timeout: 10))
    onSale.switches.firstMatch.tap()
    let apply = app.buttons["顯示 1 件商品"]
    XCTAssertTrue(apply.waitForExistence(timeout: 10))
    apply.tap()
    let removeFilter = app.buttons["移除條件：特價"]
    XCTAssertTrue(removeFilter.waitForExistence(timeout: 10))

    try audit(
      app, rows: app.scrollViews.containing(.button, identifier: "移除條件：特價"),
      exceptions: [.clippedSearchField])
  }

  @MainActor
  func testSearchStart() throws {
    let app = launch()
    _ = openSearch(app)
    XCTAssertTrue(app.element(containing: FixedResponses.recentSearch).exists)

    try audit(app, exceptions: [.clippedSearchField])
  }

  @MainActor
  func testSearchResults() throws {
    let app = launch()
    openResults(app)

    try audit(app, exceptions: [.clippedSearchField])
  }

  @MainActor
  func testAccountAsGuest() throws {
    let app = launch()
    openAccount(app, showing: "不登入也能瀏覽與搜尋商品。")

    try audit(app)
  }

  @MainActor
  func testAccountAsMember() throws {
    let app = launch(account: .member)
    openAccount(app, showing: FixedResponses.memberName)

    try audit(app)
  }

  @MainActor
  func testAccountWhenSuspended() throws {
    let app = launch(account: .suspended)
    openAccount(app, showing: "帳號已停權，部分功能受限")

    try audit(app)
  }

  @MainActor
  func testLoginSheet() throws {
    let app = launch()
    openAccount(app, showing: "不登入也能瀏覽與搜尋商品。")
    app.buttons["登入／註冊"].tap()
    XCTAssertTrue(app.buttons["GIDSignInButton"].waitForExistence(timeout: 10))

    try audit(app)
  }
}

final class DarkAccessibilityUITests: AccessibilityUITests {
  @MainActor override class var appearance: XCUIDevice.Appearance { .dark }
}
