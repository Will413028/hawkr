import SwiftUI

#if canImport(UIKit)
  import UIKit

  typealias PlatformColor = UIColor
#else
  import AppKit

  typealias PlatformColor = NSColor
#endif

public struct ColorSet: Hashable, Sendable {
  public let light: UInt32
  public let dark: UInt32
  public let lightHighContrast: UInt32
  public let darkHighContrast: UInt32

  public func value(isDark: Bool, isHighContrast: Bool) -> UInt32 {
    switch (isDark, isHighContrast) {
    case (false, false): light
    case (true, false): dark
    case (false, true): lightHighContrast
    case (true, true): darkHighContrast
    }
  }

  #if !canImport(UIKit)
    func value(matching appearance: NSAppearance.Name?) -> UInt32 {
      let highContrastDark = appearance == .accessibilityHighContrastDarkAqua
      return value(
        isDark: appearance == .darkAqua || highContrastDark,
        isHighContrast: appearance == .accessibilityHighContrastAqua || highContrastDark)
    }
  #endif

  public var color: Color {
    #if canImport(UIKit)
      Color(uiColor: platformColor)
    #else
      Color(nsColor: platformColor)
    #endif
  }

  var platformColor: PlatformColor {
    #if canImport(UIKit)
      UIColor { traits in
        PlatformColor(
          rgba: RGBA(
            value(
              isDark: traits.userInterfaceStyle == .dark,
              isHighContrast: traits.accessibilityContrast == .high)))
      }
    #else
      NSColor(name: nil) { appearance in
        PlatformColor(
          rgba: RGBA(
            value(
              matching: appearance.bestMatch(from: [
                .aqua, .darkAqua, .accessibilityHighContrastAqua,
                .accessibilityHighContrastDarkAqua,
              ]))))
      }
    #endif
  }
}

struct RGBA {
  let red: CGFloat
  let green: CGFloat
  let blue: CGFloat
  let alpha: CGFloat

  init(_ value: UInt32) {
    red = CGFloat(value >> 24 & 0xFF) / 255
    green = CGFloat(value >> 16 & 0xFF) / 255
    blue = CGFloat(value >> 8 & 0xFF) / 255
    alpha = CGFloat(value & 0xFF) / 255
  }
}

extension PlatformColor {
  fileprivate convenience init(rgba: RGBA) {
    #if canImport(UIKit)
      self.init(red: rgba.red, green: rgba.green, blue: rgba.blue, alpha: rgba.alpha)
    #else
      self.init(srgbRed: rgba.red, green: rgba.green, blue: rgba.blue, alpha: rgba.alpha)
    #endif
  }
}
