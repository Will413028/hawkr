import XCTest

struct SystemException: Hashable {
  let auditType: XCUIAccessibilityAuditType
  let elementType: XCUIElement.ElementType
  let reason: String
  let removeWhen: String

  static let clippedSearchField = SystemException(
    auditType: .textClipped, elementType: .searchField,
    reason: "The system search tab fixes the height of its field at the largest text size.",
    removeWhen: "The iOS version in CI no longer reports it.")

  func hash(into hasher: inout Hasher) {
    hasher.combine(auditType.rawValue)
    hasher.combine(elementType)
  }
}

@MainActor
final class ScreenAudit {
  private struct Item: Hashable {
    let type: UInt
    let label: String
  }

  private static let maximumStops = 30

  private let app: XCUIApplication
  private let rows: XCUIElementQuery?
  private let bottomInset: XCUIElement?
  private let exceptions: Set<SystemException>
  private var usedExceptions: Set<SystemException> = []
  private var obscured: Set<Item> = []
  private var exposed: Set<Item> = []
  private(set) var issues: [String] = []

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
    try auditStops(direction: -1) {}
    if rows != nil {
      try auditStops(direction: 1) { self.moveRowsToEnd() }
    }
    for item in obscured.subtracting(exposed) {
      issues.append("Never fully visible while a contrast issue was reported: \(item.label)")
    }
    for exception in exceptions.subtracting(usedExceptions) {
      issues.append("Exception no longer needed, remove it: \(exception.reason)")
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

  private func auditStops(direction: CGFloat, prepare: () -> Void) throws {
    for _ in 0..<Self.maximumStops {
      prepare()
      try auditStop()
      let before = positions()
      let area = clearArea
      drag(
        from: CGPoint(x: area.midX, y: area.midY - direction * area.height / 4),
        by: CGVector(dx: 0, dy: direction * area.height / 2))
      if positions() == before { return }
    }
    issues.append("The end was not reached after \(Self.maximumStops) stops")
  }

  private func auditStop() throws {
    let area = clearArea
    for element in visibleTexts() where Self.contains(area, element.frame) {
      exposed.insert(Item(type: element.elementType.rawValue, label: element.label))
    }
    try app.performAccessibilityAudit { issue in
      self.record(issue, area: area)
      return true
    }
  }

  private func record(_ issue: XCUIAccessibilityAuditIssue, area: CGRect) {
    guard let element = issue.element else {
      add("\(issue.compactDescription): \(issue.detailedDescription) unknown element")
      return
    }
    if let exception = exceptions.first(where: {
      $0.auditType == issue.auditType && $0.elementType == element.elementType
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
    if !issues.contains(issue) { issues.append(issue) }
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

  private func positions() -> Set<String> {
    Set(visibleTexts().map { "\($0.elementType.rawValue) \($0.label) \($0.frame)" })
  }

  private func moveRowsToEnd() {
    guard let rows else { return }
    let area = clearArea
    for row in rows.allElementsBoundByIndex {
      let visible = row.frame.intersection(area)
      if visible.isNull || visible.height < 20 { continue }
      for _ in 0..<2 {
        drag(
          from: CGPoint(x: area.maxX - 40, y: visible.midY),
          by: CGVector(dx: 80 - area.width, dy: 0))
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
