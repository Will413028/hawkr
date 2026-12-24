import SwiftUI
import Testing

@testable import HawkrDesign

#if canImport(AppKit)
  import AppKit
#endif

struct Appearance: Sendable, CustomTestStringConvertible {
  let isDark: Bool
  let isHighContrast: Bool
  let secondaryText: UInt32

  var testDescription: String { "dark \(isDark), high contrast \(isHighContrast)" }

  #if canImport(AppKit)
    var name: NSAppearance.Name {
      switch (isDark, isHighContrast) {
      case (false, false): .aqua
      case (true, false): .darkAqua
      case (false, true): .accessibilityHighContrastAqua
      case (true, true): .accessibilityHighContrastDarkAqua
      }
    }
  #endif

  static let all = [
    Appearance(isDark: false, isHighContrast: false, secondaryText: 0x5A61_54FF),
    Appearance(isDark: true, isHighContrast: false, secondaryText: 0xF5F7_FAA8),
    Appearance(isDark: false, isHighContrast: true, secondaryText: 0x4249_3FFF),
    Appearance(isDark: true, isHighContrast: true, secondaryText: 0xF5F7_FAD1),
  ]
}

struct ColorSetTests {
  @Test(arguments: Appearance.all)
  func picksTheValueOfTheAppearance(appearance: Appearance) {
    let value = DesignTokens.Colors.secondaryText.value(
      isDark: appearance.isDark, isHighContrast: appearance.isHighContrast)
    #expect(value == appearance.secondaryText)
  }

  @Test func readsComponentsAsRedGreenBlueAlpha() {
    let components = RGBA(0xFF80_0033)
    #expect(components.red == 1)
    #expect(components.green == 128.0 / 255)
    #expect(components.blue == 0)
    #expect(components.alpha == 0.2)
  }

  #if canImport(AppKit)
    @Test(arguments: Appearance.all)
    func readsTheMatchedSystemAppearance(appearance: Appearance) {
      let value = DesignTokens.Colors.secondaryText.value(matching: appearance.name)
      #expect(value == appearance.secondaryText)
    }

    @Test(arguments: Appearance.all.filter { !$0.isHighContrast })
    func dynamicColorFollowsLightAndDark(appearance: Appearance) throws {
      var resolved: NSColor?
      try #require(NSAppearance(named: appearance.name)).performAsCurrentDrawingAppearance {
        resolved = DesignTokens.Colors.secondaryText.platformColor.usingColorSpace(.sRGB)
      }
      let color = try #require(resolved)
      let expected = RGBA(appearance.secondaryText)
      #expect(abs(color.redComponent - expected.red) < 0.001)
      #expect(abs(color.greenComponent - expected.green) < 0.001)
      #expect(abs(color.blueComponent - expected.blue) < 0.001)
      #expect(abs(color.alphaComponent - expected.alpha) < 0.001)
    }
  #endif
}
