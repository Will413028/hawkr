import Foundation
import HawkrAPI
import Testing

@testable import HawkrUIText

struct GoldenCase: Decodable, Sendable {
  let key: String
  let fn: String
  let value: String?
  let audience: String
  let locale: String
  let params: [String: GoldenParam]?
  let want: String?

  func string(_ name: String) throws -> String {
    guard case .string(let found) = params?[name] else { throw GoldenError.unknown(name) }
    return found
  }

  func integer(_ name: String) throws -> Int {
    guard case .integer(let found) = params?[name] else { throw GoldenError.unknown(name) }
    return found
  }
}

enum GoldenParam: Decodable, Sendable {
  case string(String)
  case integer(Int)

  init(from decoder: any Decoder) throws {
    let container = try decoder.singleValueContainer()
    if let number = try? container.decode(Int.self) {
      self = .integer(number)
    } else {
      self = .string(try container.decode(String.self))
    }
  }
}

enum GoldenError: Error {
  case unknown(String)
}

@Suite struct GoldenTests {
  @Test func matchesEverySharedGoldenCase() throws {
    let url = try #require(Bundle.module.url(forResource: "golden.gen", withExtension: "json"))
    let cases = try JSONDecoder().decode([GoldenCase].self, from: Data(contentsOf: url))

    #expect(cases.count > 0)
    for golden in cases {
      #expect(golden.audience == "default", "\(golden.key)")
      let locale = try #require(UiLocale(rawValue: golden.locale))
      let got = try goldenText(golden, locale)
      #expect(got == golden.want, "\(golden.key) \(golden.locale) \(golden.params ?? [:])")
    }
  }
}
