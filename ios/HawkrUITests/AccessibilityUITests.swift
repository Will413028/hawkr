import XCTest

class AccessibilityUITests: XCTestCase {
  @MainActor class var appearance: XCUIDevice.Appearance { .light }

  @MainActor private static let passes: [(contentSize: String, types: XCUIAccessibilityAuditType)] =
    [
      ("UICTContentSizeCategoryAccessibilityXXXL", .all.subtracting(ScreenAudit.resizing)),
      ("UICTContentSizeCategoryL", ScreenAudit.resizing),
    ]

  override func setUp() {
    continueAfterFailure = false
  }

  @MainActor
  private func launch(contentSize: String, account: FixedResponses.Account?) -> XCUIApplication {
    XCUIDevice.shared.appearance = Self.appearance
    let app = XCUIApplication.launchedWithFixedResponses(
      contentSize: contentSize, account: account)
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
    account: FixedResponses.Account? = nil,
    rows: ((XCUIApplication) -> XCUIElementQuery)? = nil,
    bottomInset: ((XCUIApplication) -> XCUIElement)? = nil,
    exceptions: Set<SystemException> = [], open: (XCUIApplication) -> Void
  ) throws {
    var issues: [String] = []
    var enlargedHeights: [ScreenAudit.Item: CGFloat] = [:]
    for pass in Self.passes {
      let app = launch(contentSize: pass.contentSize, account: account)
      open(app)
      let audit = ScreenAudit(
        app, types: pass.types, rows: rows?(app), bottomInset: bottomInset?(app),
        exceptions: exceptions, enlargedHeights: enlargedHeights)
      try audit.run()
      enlargedHeights = audit.smallestHeights
      audit.screenshots.forEach(add)
      issues += audit.issues
    }
    XCTAssertEqual(issues, [])
  }

  @MainActor
  func testHome() throws {
    try audit(rows: { $0.scrollViews.scrollViews }, open: { _ in })
  }

  @MainActor
  func testCategories() throws {
    try audit { app in
      app.tabBars.buttons["分類"].tap()
      XCTAssertTrue(app.element(containing: "fixed-category").waitForExistence(timeout: 10))
    }
  }

  @MainActor
  func testProductList() throws {
    try audit(exceptions: [.unnamedProductListText]) { app in
      app.tabBars.buttons["分類"].tap()
      let category = app.element(containing: "fixed-category")
      XCTAssertTrue(category.waitForExistence(timeout: 10))
      category.tap()
      XCTAssertTrue(
        app.element(containing: FixedResponses.searchProduct).waitForExistence(timeout: 10))
    }
  }

  @MainActor
  func testFilterSheet() throws {
    try audit(
      bottomInset: { $0.buttons["顯示 1 件商品"] },
      open: { app in
        openResults(app)
        app.buttons["篩選"].tap()
        let apply = app.buttons["顯示 1 件商品"]
        XCTAssertTrue(apply.waitForExistence(timeout: 10))
      })
  }

  @MainActor
  func testFilteredResults() throws {
    try audit(
      rows: { $0.scrollViews.containing(.button, identifier: "移除條件：特價") },
      exceptions: [.clippedSearchField],
      open: { app in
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
      })
  }

  @MainActor
  func testSearchStart() throws {
    try audit(exceptions: [.clippedSearchField]) { app in
      _ = openSearch(app)
      XCTAssertTrue(app.element(containing: FixedResponses.recentSearch).exists)
    }
  }

  @MainActor
  func testSearchResults() throws {
    try audit(exceptions: [.clippedSearchField]) { app in
      openResults(app)
    }
  }

  @MainActor
  func testAccountAsGuest() throws {
    try audit { app in
      openAccount(app, showing: "不登入也能瀏覽與搜尋商品。")
    }
  }

  @MainActor
  func testAccountAsMember() throws {
    try audit(account: .member) { app in
      openAccount(app, showing: FixedResponses.memberName)
    }
  }

  @MainActor
  func testAccountWhenSuspended() throws {
    try audit(account: .suspended) { app in
      openAccount(app, showing: "帳號已停權，部分功能受限")
    }
  }

  @MainActor
  func testLoginSheet() throws {
    try audit(exceptions: [.fixedLineButtonText]) { app in
      openAccount(app, showing: "不登入也能瀏覽與搜尋商品。")
      app.buttons["登入／註冊"].tap()
      XCTAssertTrue(app.buttons["GIDSignInButton"].waitForExistence(timeout: 10))
    }
  }
}

final class DarkAccessibilityUITests: AccessibilityUITests {
  @MainActor override class var appearance: XCUIDevice.Appearance { .dark }
}
