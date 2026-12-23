import HawkrAPI
import Testing

@testable import HawkrKit

@Suite struct MoneyTests {
  private func proto(_ code: String, _ units: Int64, _ nanos: Int32 = 0) -> Google_Type_Money {
    var money = Google_Type_Money()
    money.currencyCode = code
    money.units = units
    money.nanos = nanos
    return money
  }

  private func money(_ code: String, _ units: Int64, _ nanos: Int32 = 0) throws -> Money {
    try Money(proto(code, units, nanos))
  }

  @Test(
    arguments: [
      ("TWD", 490, 0, 490),
      ("TWD", -490, 0, -490),
      ("USD", 12, 500_000_000, 1250),
      ("USD", -12, -500_000_000, -1250),
      ("USD", 0, -500_000_000, -50),
      ("USD", 0, 10_000_000, 1),
    ] as [(String, Int64, Int32, Int64)])
  func convertsToMinorUnits(code: String, units: Int64, nanos: Int32, minor: Int64) throws {
    let money = try money(code, units, nanos)

    #expect(money.currencyCode == code)
    #expect(money.minorUnits == minor)
  }

  @Test(
    arguments: [
      ("JPY", 1, 0, MoneyError.unknownCurrency("JPY")),
      ("", 0, 0, MoneyError.unknownCurrency("")),
      ("USD", 0, 1_000_000_000, MoneyError.nanosOutOfRange),
      ("USD", 0, -1_000_000_000, MoneyError.nanosOutOfRange),
      ("USD", -1, 500_000_000, MoneyError.signMismatch),
      ("USD", 1, -500_000_000, MoneyError.signMismatch),
      ("USD", 0, 5_000_000, MoneyError.finerThanMinorUnit),
      ("TWD", 1, 500_000_000, MoneyError.finerThanMinorUnit),
      ("USD", Int64.max, 0, MoneyError.overflow),
      ("USD", Int64.min, 0, MoneyError.overflow),
      ("USD", 92_233_720_368_547_758, 80_000_000, MoneyError.overflow),
      ("USD", -92_233_720_368_547_758, -90_000_000, MoneyError.overflow),
    ] as [(String, Int64, Int32, MoneyError)])
  func rejectsInvalidAmounts(code: String, units: Int64, nanos: Int32, error: MoneyError) {
    #expect(throws: error) {
      try money(code, units, nanos)
    }
  }

  @Test(
    arguments: [
      ("TWD", 0, 0, "NT$0"),
      ("TWD", 490, 0, "NT$490"),
      ("TWD", 2480, 0, "NT$2,480"),
      ("TWD", 1_234_567, 0, "NT$1,234,567"),
      ("TWD", -490, 0, "-NT$490"),
      ("TWD", Int64.min, 0, "-NT$9,223,372,036,854,775,808"),
      ("USD", 12, 500_000_000, "US$12.50"),
      ("USD", 0, 50_000_000, "US$0.05"),
      ("USD", -1234, -500_000_000, "-US$1,234.50"),
    ] as [(String, Int64, Int32, String)])
  func formatsWithoutASpaceAfterTheSymbol(
    code: String, units: Int64, nanos: Int32, text: String
  ) throws {
    #expect(try money(code, units, nanos).formatted == text)
  }

  @Test func formatsARangeWithOneSymbol() throws {
    let low = try money("TWD", 680)
    let high = try money("TWD", 1280)

    #expect(Money.formattedRange(low, high) == "NT$680–1,280")
  }

  @Test func formatsARangeWithEqualEndsAsOneAmount() throws {
    let price = try money("TWD", 680)

    #expect(Money.formattedRange(price, price) == "NT$680")
  }

  @Test func keepsBothSymbolsInARangeOfTwoCurrencies() throws {
    let low = try money("TWD", 680)
    let high = try money("USD", 30)

    #expect(Money.formattedRange(low, high) == "NT$680–US$30.00")
  }
}
