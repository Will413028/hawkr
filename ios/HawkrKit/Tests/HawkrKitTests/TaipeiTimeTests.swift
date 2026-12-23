import Foundation
import Testing

@testable import HawkrKit

@Suite struct TaipeiTimeTests {
  private func instant(_ text: String) throws -> Date {
    try Date(text, strategy: .iso8601)
  }

  @Test(arguments: [
    ("zh-TW", "2026年12月9日"),
    ("zh-Hant-TW", "2026年12月9日"),
    ("zh-TW@calendar=roc", "2026年12月9日"),
    ("en_US", "December 9, 2026"),
  ])
  func formatsTheTaipeiDate(locale: String, text: String) throws {
    let date = try instant("2026-12-08T16:30:00Z")

    #expect(TaipeiTime.date(date, locale: Locale(identifier: locale)) == text)
  }

  @Test(arguments: [
    ("2026-12-08T16:05:00Z", "zh-TW", "2026年12月9日 00:05"),
    ("2026-12-09T07:05:00Z", "zh-TW", "2026年12月9日 15:05"),
    ("2026-12-09T07:05:00Z", "en_US", "December 9, 2026 at 15:05"),
  ])
  func formatsTheTaipeiDateWithA24HourClock(utc: String, locale: String, text: String) throws {
    let date = try instant(utc)

    #expect(TaipeiTime.dateTime(date, locale: Locale(identifier: locale)) == text)
  }

  @Test(arguments: [
    ("Asia/Taipei", true),
    ("Asia/Shanghai", true),
    ("Asia/Tokyo", false),
    ("UTC", false),
  ])
  func comparesTheDeviceOffsetWithTaipei(identifier: String, matches: Bool) throws {
    let date = try instant("2026-12-09T07:05:00Z")
    let device = try #require(TimeZone(identifier: identifier))

    #expect(TaipeiTime.matchesDeviceOffset(at: date, device: device) == matches)
  }

  @Test func comparesTheOffsetAtTheGivenInstant() throws {
    let summer = try instant("1979-07-15T00:00:00Z")
    let shanghai = try #require(TimeZone(identifier: "Asia/Shanghai"))

    #expect(!TaipeiTime.matchesDeviceOffset(at: summer, device: shanghai))
  }
}
