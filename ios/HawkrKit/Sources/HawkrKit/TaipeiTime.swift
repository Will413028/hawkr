import Foundation

public enum TaipeiTime {
  public static func date(_ date: Date, locale: Locale) -> String {
    date.formatted(style(date: .long, time: .omitted, locale: locale))
  }

  public static func dateTime(_ date: Date, locale: Locale) -> String {
    date.formatted(style(date: .long, time: .shortened, locale: locale))
  }

  public static func matchesDeviceOffset(at date: Date, device: TimeZone = .autoupdatingCurrent)
    -> Bool
  {
    device.secondsFromGMT(for: date) == timeZone.secondsFromGMT(for: date)
  }

  private static let timeZone = TimeZone(identifier: "Asia/Taipei")!

  private static func style(
    date: Date.FormatStyle.DateStyle, time: Date.FormatStyle.TimeStyle, locale: Locale
  ) -> Date.FormatStyle {
    var components = Locale.Components(locale: locale)
    components.hourCycle = .zeroToTwentyThree
    return Date.FormatStyle(
      date: date, time: time, locale: Locale(components: components),
      calendar: Calendar(identifier: .gregorian), timeZone: timeZone)
  }
}
