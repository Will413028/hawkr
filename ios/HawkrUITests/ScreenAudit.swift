import XCTest

struct SystemException: Hashable {
  let auditType: XCUIAccessibilityAuditType
  let elementType: XCUIElement.ElementType?
  var label: String?
  let reason: String
  let removeWhen: String

  static let clippedSearchField = SystemException(
    auditType: .textClipped, elementType: .searchField,
    reason: "The system search tab fixes the height of its field at the largest text size.",
    removeWhen: "The iOS version in CI no longer reports it.")

  static let fixedLineButtonText = SystemException(
    auditType: .dynamicType, elementType: .staticText, label: "使用 LINE 登入",
    reason: "The LINE SDK button fixes its text size as part of the brand style.",
    removeWhen: "The LINE SDK button supports Dynamic Type.")

  static let unnamedProductListText = SystemException(
    auditType: .textClipped, elementType: nil,
    reason: "The audit reports one clipped text on the product list without naming an element.",
    removeWhen: "The iOS version in CI names the element or no longer reports it.")

  func hash(into hasher: inout Hasher) {
    hasher.combine(auditType.rawValue)
    hasher.combine(elementType)
    hasher.combine(label)
  }
}

@MainActor
final class ScreenAudit {
  struct Item: Hashable {
    let type: UInt
    let label: String
  }

  private static let maximumStops = 12
  private static let maximumAttempts = 3
  private static let positionTolerance = 24
  private static let precise: XCUIGestureVelocity = 150
  private static let minimumGrowth: CGFloat = 1.5

  static let resizing: XCUIAccessibilityAuditType = [.dynamicType, .textClipped]

  private let app: XCUIApplication
  private let types: XCUIAccessibilityAuditType
  private let rows: XCUIElementQuery?
  private let bottomInset: XCUIElement?
  private let exceptions: Set<SystemException>
  private let enlargedHeights: [Item: CGFloat]
  private var usedExceptions: Set<SystemException> = []
  private var stop = 0
  private var obscured: Set<Item> = []
  private var exposed: Set<Item> = []
  private(set) var smallestHeights: [Item: CGFloat] = [:]
  private(set) var issues: [String] = []
  private(set) var screenshots: [XCTAttachment] = []

  init(
    _ app: XCUIApplication, types: XCUIAccessibilityAuditType, rows: XCUIElementQuery? = nil,
    bottomInset: XCUIElement? = nil,
    exceptions: Set<SystemException> = [], enlargedHeights: [Item: CGFloat] = [:]
  ) {
    self.app = app
    self.types = types
    self.rows = rows
    self.bottomInset = bottomInset
    self.exceptions = exceptions.filter { types.contains($0.auditType) }
    self.enlargedHeights = enlargedHeights
  }

  func run() throws {
    try auditStops()
    for item in obscured.subtracting(exposed) {
      add("Never fully visible while a contrast issue was reported: \(item.label)")
    }
    for exception in exceptions.subtracting(usedExceptions) {
      add("Exception no longer needed, remove it: \(exception.reason)")
    }
  }

  private var clearArea: CGRect {
    let window = app.windows.firstMatch.frame
    let top = app.navigationBars.allElementsBoundByIndex.map(\.frame.maxY).max() ?? window.minY
    var bars = app.tabBars.allElementsBoundByIndex + app.searchFields.allElementsBoundByIndex
    if let bottomInset { bars.append(bottomInset) }
    let bottom =
      bars.map(\.frame.minY).filter { $0 > window.midY }.min().map { $0 - 8 } ?? window.maxY
    return CGRect(x: window.minX, y: top, width: window.width, height: bottom - top)
  }

  private func auditStops() throws {
    for number in 0..<Self.maximumStops {
      stop = number
      let arrived = contentTops()
      try auditStop { self.scroll(backTo: arrived) }
      scroll(backTo: arrived)
      if rows != nil {
        moveRows(toEnd: true)
        try auditStop {
          self.moveRows(toEnd: false)
          self.scroll(backTo: arrived)
          self.moveRows(toEnd: true)
        }
        moveRows(toEnd: false)
        scroll(backTo: arrived)
      }
      scrollDown()
      if Self.shift(from: arrived, to: contentTops()) == 0 { return }
    }
    add("The end was not reached after \(Self.maximumStops) stops")
  }

  private func scroll(backTo arrived: [Item: Int]) {
    let limit = Int(clearArea.height / 2)
    for _ in 0..<Self.maximumStops {
      guard let shift = Self.shift(from: arrived, to: contentTops()) else {
        scrollDown()
        continue
      }
      if abs(shift) <= Self.positionTolerance { return }
      drag(vertically: CGFloat(max(-limit, min(limit, -shift))), velocity: Self.precise)
    }
    add("Stop \(stop) was not reached again after the audit")
  }

  private static func shift(from before: [Item: Int], to after: [Item: Int]) -> Int? {
    let shared = before.keys.filter { after[$0] != nil }
    let moves = shared.map { after[$0]! - before[$0]! }.filter { abs($0) > 1 }.sorted()
    if !moves.isEmpty { return moves[moves.count / 2] }
    return shared.count * 2 >= before.count ? 0 : nil
  }

  private func auditStop(beforeRetry: () -> Void) throws {
    let area = clearArea
    for element in visibleTexts() {
      let item = Item(type: element.elementType.rawValue, label: element.label)
      let height = element.frame.height
      smallestHeights[item] = min(smallestHeights[item] ?? height, height)
      if Self.contains(area, element.frame) { exposed.insert(item) }
    }
    try audit(area: area, beforeRetry: beforeRetry)
  }

  private func audit(area: CGRect, beforeRetry: () -> Void) throws {
    for attempt in 1...Self.maximumAttempts {
      var found: [XCUIAccessibilityAuditIssue] = []
      var hasLostElement = false
      try app.performAccessibilityAudit(for: types) { issue in
        found.append(issue)
        if issue.element == nil { hasLostElement = true }
        return true
      }
      if hasLostElement, attempt < Self.maximumAttempts {
        beforeRetry()
        continue
      }
      for issue in found { record(issue, area: area) }
      return
    }
  }

  private func record(_ issue: XCUIAccessibilityAuditIssue, area: CGRect) {
    guard let element = issue.element else {
      let unnamed = exceptions.first { $0.auditType == issue.auditType && $0.elementType == nil }
      if let unnamed, usedExceptions.insert(unnamed).inserted { return }
      add(
        "\(issue.compactDescription): \(issue.detailedDescription) unknown element at stop \(stop)")
      return
    }
    if let exception = exceptions.first(where: {
      $0.auditType == issue.auditType && $0.elementType == element.elementType
        && ($0.label == nil || $0.label == element.label)
    }) {
      usedExceptions.insert(exception)
      return
    }
    let frame = element.frame
    if issue.auditType == .dynamicType, grows(element, from: frame.height) { return }
    if issue.auditType == .contrast {
      if !element.isEnabled { return }
      if frame.height <= area.height, !Self.contains(area, frame) {
        obscured.insert(Item(type: element.elementType.rawValue, label: element.label))
        return
      }
    }
    add(
      "\(issue.compactDescription): \(issue.detailedDescription) "
        + "\(element.elementType.rawValue) \(element.label) \(frame) in \(area)")
  }

  private func grows(_ element: XCUIElement, from height: CGFloat) -> Bool {
    let item = Item(type: element.elementType.rawValue, label: element.label)
    guard height > 0, let enlarged = enlargedHeights[item] else { return false }
    return enlarged >= height * Self.minimumGrowth
  }

  private func add(_ issue: String) {
    if issues.contains(issue) { return }
    issues.append(issue)
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "\(issues.count) \(issue.prefix(80))"
    screenshot.lifetime = .keepAlways
    screenshots.append(screenshot)
  }

  private static func contains(_ area: CGRect, _ frame: CGRect) -> Bool {
    frame.minY >= area.minY && frame.maxY <= area.maxY
      && frame.minX >= area.minX && frame.maxX <= area.maxX
  }

  private func visibleTexts() -> [any XCUIElementSnapshot] {
    guard let root = try? app.snapshot() else { return [] }
    var found: [any XCUIElementSnapshot] = []
    var pending = root.children
    while let next = pending.popLast() {
      if !next.label.isEmpty { found.append(next) }
      pending += next.children
    }
    return found
  }

  private func contentTops() -> [Item: Int] {
    let area = clearArea
    var tops: [Item: Int] = [:]
    var repeated: Set<Item> = []
    for element in visibleTexts() where element.frame.intersects(area) {
      let item = Item(type: element.elementType.rawValue, label: element.label)
      let top = Int(element.frame.minY.rounded())
      if let known = tops[item], known != top { repeated.insert(item) }
      tops[item] = top
    }
    return tops.filter { !repeated.contains($0.key) }
  }

  private func scrollDown() {
    drag(vertically: -clearArea.height / 2)
  }

  private func drag(vertically distance: CGFloat, velocity: XCUIGestureVelocity = .default) {
    let area = clearArea
    drag(
      from: CGPoint(x: area.midX, y: area.midY - distance / 2), by: CGVector(dx: 0, dy: distance),
      velocity: velocity)
  }

  private func moveRows(toEnd: Bool) {
    guard let rows else { return }
    let area = clearArea
    for row in rows.allElementsBoundByIndex {
      let visible = row.frame.intersection(area)
      if visible.isNull || visible.height < 20 { continue }
      for _ in 0..<2 {
        drag(
          from: CGPoint(x: toEnd ? area.maxX - 40 : area.minX + 40, y: visible.midY),
          by: CGVector(dx: (toEnd ? -1 : 1) * (area.width - 80), dy: 0))
      }
    }
  }

  private func drag(
    from start: CGPoint, by offset: CGVector, velocity: XCUIGestureVelocity = .default
  ) {
    let origin = app.coordinate(withNormalizedOffset: .zero)
    let from = origin.withOffset(CGVector(dx: start.x, dy: start.y))
    from.press(
      forDuration: 0.05, thenDragTo: from.withOffset(offset), withVelocity: velocity,
      thenHoldForDuration: 0.3)
  }
}
