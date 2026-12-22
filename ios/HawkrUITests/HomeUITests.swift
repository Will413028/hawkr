import XCTest

final class HomeUITests: XCTestCase {
  @MainActor
  func testShowsOnlyCollectionBlockTitlesFromTheFixedResponse() {
    let app = XCUIApplication()
    app.launchEnvironment["HAWKR_HOME_BLOCKS_JSON"] = """
      {
        "blocks": [
          {"position": 1, "kind": "HOME_BLOCK_KIND_COLLECTION", "title": "fixed-collection"},
          {"position": 2, "kind": "HOME_BLOCK_KIND_RECOMMENDED_SELLERS", "title": "fixed-sellers"}
        ]
      }
      """
    app.launch()

    XCTAssertTrue(app.staticTexts["fixed-collection"].waitForExistence(timeout: 30))
    XCTAssertFalse(app.staticTexts["fixed-sellers"].exists)
  }
}
