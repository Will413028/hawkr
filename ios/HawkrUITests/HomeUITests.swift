import XCTest

final class HomeUITests: XCTestCase {
  @MainActor
  func testShowsOnlyCollectionBlockTitlesFromTheFixedResponse() {
    let app = XCUIApplication()
    app.launchEnvironment["HAWKR_FIXED_RESPONSES_JSON"] = """
      {
        "hawkr.discovery.v1alpha1.DiscoveryPublicService/ListHomeBlocks": {
          "blocks": [
            {
              "position": 1,
              "kind": "HOME_BLOCK_KIND_COLLECTION",
              "title": "fixed-collection",
              "products": [
                {
                  "id": "fixed-product",
                  "minPrice": {"currencyCode": "TWD", "units": "100"},
                  "maxPrice": {"currencyCode": "TWD", "units": "100"}
                }
              ]
            },
            {"position": 2, "kind": "HOME_BLOCK_KIND_RECOMMENDED_SELLERS", "title": "fixed-sellers"}
          ]
        }
      }
      """
    app.launch()

    XCTAssertTrue(app.staticTexts["fixed-collection"].waitForExistence(timeout: 30))
    XCTAssertFalse(app.staticTexts["fixed-sellers"].exists)
  }
}
