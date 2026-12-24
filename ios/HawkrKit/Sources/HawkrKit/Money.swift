import HawkrAPI

public enum MoneyError: Error, Equatable, Sendable {
  case unknownCurrency(String)
  case nanosOutOfRange
  case signMismatch
  case finerThanMinorUnit
  case overflow
}

public struct Money: Hashable, Sendable {
  public let currencyCode: String
  public let minorUnits: Int64

  init(_ money: Google_Type_Money) throws {
    let code = money.currencyCode
    guard let decimals = bookingDecimals[code] else { throw MoneyError.unknownCurrency(code) }
    let units = money.units
    let nanos = Int64(money.nanos)
    guard nanos.magnitude < Self.nanosPerUnit.magnitude else { throw MoneyError.nanosOutOfRange }
    guard !(units < 0 && nanos > 0), !(units > 0 && nanos < 0) else {
      throw MoneyError.signMismatch
    }
    let scale = Self.scale(decimals)
    let step = Self.nanosPerUnit / scale
    guard nanos.isMultiple(of: step) else { throw MoneyError.finerThanMinorUnit }
    let (scaled, scaleOverflow) = units.multipliedReportingOverflow(by: scale)
    let (minor, sumOverflow) = scaled.addingReportingOverflow(nanos / step)
    guard !scaleOverflow, !sumOverflow else { throw MoneyError.overflow }
    currencyCode = code
    minorUnits = minor
  }

  init?(majorUnits: Int64, currencyCode: String) {
    guard let decimals = bookingDecimals[currencyCode] else { return nil }
    let (minor, overflow) = majorUnits.multipliedReportingOverflow(by: Self.scale(decimals))
    guard !overflow else { return nil }
    self.currencyCode = currencyCode
    minorUnits = minor
  }

  var majorUnitsText: String {
    String(minorUnits / Self.scale(bookingDecimals[currencyCode] ?? 0))
  }

  public var formatted: String {
    sign + symbol + digits
  }

  public static func formattedRange(_ low: Money, _ high: Money) -> String {
    if low == high { return low.formatted }
    let upper = low.currencyCode == high.currencyCode ? high.sign + high.digits : high.formatted
    return "\(low.formatted)–\(upper)"
  }

  private static let nanosPerUnit: Int64 = 1_000_000_000

  private static let symbols = ["TWD": "NT$", "USD": "US$"]

  private static func scale(_ decimals: Int) -> Int64 {
    (0..<decimals).reduce(1) { value, _ in value * 10 }
  }

  private var sign: String { minorUnits < 0 ? "-" : "" }

  private var symbol: String { Self.symbols[currencyCode] ?? currencyCode }

  private var digits: String {
    let decimals = bookingDecimals[currencyCode] ?? 0
    let scale = Self.scale(decimals).magnitude
    var whole = String(minorUnits.magnitude / scale)
    for offset in stride(from: whole.count - 3, to: 0, by: -3) {
      whole.insert(",", at: whole.index(whole.startIndex, offsetBy: offset))
    }
    guard decimals > 0 else { return whole }
    let fraction = String(minorUnits.magnitude % scale)
    return "\(whole).\(String(repeating: "0", count: decimals - fraction.count))\(fraction)"
  }
}
