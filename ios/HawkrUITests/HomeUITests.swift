import XCTest

final class HomeUITests: XCTestCase {
  @MainActor
  func testGoesFromHomeToAListAndThenSearchesWithAFilter() {
    let app = XCUIApplication.launchedWithFixedResponses()

    XCTAssertTrue(
      app.element(containing: FixedResponses.collectionTitle).waitForExistence(timeout: 30))

    app.buttons.matching(
      NSPredicate(format: "label CONTAINS %@", FixedResponses.collectionTitle)
    ).firstMatch.tap()
    XCTAssertTrue(app.navigationBars[FixedResponses.collectionTitle].waitForExistence(timeout: 10))
    XCTAssertTrue(
      app.element(containing: FixedResponses.listedProduct).waitForExistence(timeout: 10))

    app.tabBars.buttons["搜尋"].tap()
    let field = app.searchFields.firstMatch
    XCTAssertTrue(field.waitForExistence(timeout: 10))
    field.tap()
    field.typeText("lamp\n")
    XCTAssertTrue(
      app.element(containing: FixedResponses.searchProduct).waitForExistence(timeout: 10))
    XCTAssertTrue(app.staticTexts["超過 1,000 件商品"].exists)

    app.buttons["篩選"].tap()
    let onSale = app.switches.firstMatch
    XCTAssertTrue(onSale.waitForExistence(timeout: 10))
    onSale.switches.firstMatch.tap()
    let apply = app.buttons["顯示 1 件商品"]
    XCTAssertTrue(apply.waitForExistence(timeout: 10))
    apply.tap()

    XCTAssertTrue(
      app.element(containing: FixedResponses.filteredProduct).waitForExistence(timeout: 10))
    XCTAssertTrue(app.buttons["移除條件：特價"].exists)
  }
}
