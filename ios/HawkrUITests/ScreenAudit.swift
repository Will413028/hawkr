import XCTest

struct SystemException: Hashable {
  let auditType: XCUIAccessibilityAuditType
  let elementType: XCUIElement.ElementType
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

  func hash(into hasher: inout Hasher) {
    hasher.combine(auditType.rawValue)
    hasher.combine(elementType)
    hasher.combine(label)
  }
}

@MainActor
final class ScreenAudit {
  private struct Item: Hashable {
    let type: UInt
    let label: String
  }

  private static let maximumStops = 12
  private static let maximumAttempts = 3

  private let app: XCUIApplication
  private let rows: XCUIElementQuery?
  private let bottomInset: XCUIElement?
  private let exceptions: Set<SystemException>
  private var usedExceptions: Set<SystemException> = []
  private var obscured: Set<Item> = []
  private var exposed: Set<Item> = []
  private(set) var issues: [String] = []
  private(set) var screenshots: [XCTAttachment] = []

  init(
    _ app: XCUIApplication, rows: XCUIElementQuery? = nil, bottomInset: XCUIElement? = nil,
    exceptions: Set<SystemException> = []
  ) {
    self.app = app
    self.rows = rows
    self.bottomInset = bottomInset
    self.exceptions = exceptions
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
    let start = contentTops()
    for stop in 0..<Self.maximumStops {
      let arrived = contentTops()
      let returnToStop = { self.returnTo(stop, from: start, expecting: arrived) }
      try auditStop(beforeRetry: returnToStop)
      returnToStop()
      if rows != nil {
        moveRows(toEnd: true)
        try auditStop {
          returnToStop()
          self.moveRows(toEnd: true)
        }
        returnToStop()
        moveRows(toEnd: false)
      }
      scrollDown()
      if !Self.hasMoved(arrived, contentTops()) { return }
    }
    add("The end was not reached after \(Self.maximumStops) stops")
  }

  private func returnTo(_ stop: Int, from start: [Item: Int], expecting arrived: [Item: Int]) {
    let current = contentTops()
    if !Self.hasMoved(arrived, current) { return }
    if Self.hasMoved(start, current) {
      add("The audit left the screen at an unknown position at stop \(stop)")
      return
    }
    for _ in 0..<stop { scrollDown() }
    if Self.hasMoved(arrived, contentTops()) {
      add("Stop \(stop) was not reached again after the audit")
    }
  }

  private static func hasMoved(_ before: [Item: Int], _ after: [Item: Int]) -> Bool {
    let shared = before.keys.filter { after[$0] != nil }
    return shared.isEmpty || shared.contains { abs(before[$0]! - after[$0]!) > 1 }
  }

  private func auditStop(beforeRetry: () -> Void) throws {
    let area = clearArea
    for element in visibleTexts() where Self.contains(area, element.frame) {
      exposed.insert(Item(type: element.elementType.rawValue, label: element.label))
    }
    let resizing: XCUIAccessibilityAuditType = [.dynamicType, .textClipped]
    try audit(.all.subtracting(resizing), area: area, beforeRetry: beforeRetry)
    try audit(resizing, area: area, beforeRetry: beforeRetry)
  }

  private func audit(_ types: XCUIAccessibilityAuditType, area: CGRect, beforeRetry: () -> Void)
    throws
  {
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
      add("\(issue.compactDescription): \(issue.detailedDescription) unknown element")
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
    let area = clearArea
    drag(
      from: CGPoint(x: area.midX, y: area.midY + area.height / 4),
      by: CGVector(dx: 0, dy: -area.height / 2))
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

  private func drag(from start: CGPoint, by offset: CGVector) {
    let origin = app.coordinate(withNormalizedOffset: .zero)
    let from = origin.withOffset(CGVector(dx: start.x, dy: start.y))
    from.press(
      forDuration: 0.05, thenDragTo: from.withOffset(offset), withVelocity: .default,
      thenHoldForDuration: 0.3)
  }
}
