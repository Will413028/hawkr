import Foundation
import Testing

@testable import HawkrKit

@Suite struct ImageTemplateTests {
  @Test func putsThePresetNameIntoTheTemplate() {
    let template = ImageTemplate(
      uriTemplate: "https://img.hawkr.test/i/{preset}/public/a%20b.jpg?v=1")

    #expect(
      template.url(.card)?.absoluteString
        == "https://img.hawkr.test/i/card/public/a%20b.jpg?v=1")
    #expect(
      template.url(.original)?.absoluteString
        == "https://img.hawkr.test/i/original/public/a%20b.jpg?v=1")
  }

  @Test func leavesATemplateWithoutTheVariableUnchanged() {
    let template = ImageTemplate(uriTemplate: "https://example.test/Photo.JPG?size=%7Bpreset%7D")

    #expect(
      template.url(.thumb)?.absoluteString == "https://example.test/Photo.JPG?size=%7Bpreset%7D")
  }

  @Test(arguments: [
    "",
    "https://exa mple.test/{preset}.jpg",
    "https://example.test/{other}.jpg",
    "https://example.test/圖.jpg",
  ])
  func hasNoURLWhenTheTemplateIsNotAURL(uriTemplate: String) {
    #expect(ImageTemplate(uriTemplate: uriTemplate).url(.card) == nil)
  }
}
