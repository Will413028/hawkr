import Foundation
import HawkrUIText
import Observation

public struct FilterDraft: Equatable, Sendable {
  public var categoryIDs: [String]
  public var minPrice: String
  public var maxPrice: String
  public var onSaleOnly: Bool

  public init(
    categoryIDs: [String] = [], minPrice: String = "", maxPrice: String = "",
    onSaleOnly: Bool = false
  ) {
    self.categoryIDs = categoryIDs
    self.minPrice = minPrice
    self.maxPrice = maxPrice
    self.onSaleOnly = onSaleOnly
  }
}

public enum FilterPriceError: Equatable, Sendable {
  case unreadable
  case inverted
}

public struct FilterCategoryRow: Equatable, Sendable, Identifiable {
  public let id: String
  public let name: String
  public let count: Int?
  public let isSelected: Bool
  public let isEnabled: Bool
}

@MainActor
@Observable
public final class FilterModel {
  public var draft: FilterDraft {
    didSet {
      if draft != oldValue { recount(delayed: true) }
    }
  }
  public private(set) var options: FilterOptions?
  public private(set) var isCounting = false
  private var choices: [ProductCategory] = []
  private(set) var recountTask: Task<Void, Never>?
  private var generation = 0
  private let list: ProductListModel
  private let delay: Duration
  private let sleep: @Sendable (Duration) async throws -> Void

  public init(
    list: ProductListModel,
    delay: Duration = .milliseconds(300),
    sleep: @escaping @Sendable (Duration) async throws -> Void = { try await Task.sleep(for: $0) }
  ) {
    self.list = list
    self.delay = delay
    self.sleep = sleep
    let criteria = list.criteria
    draft = FilterDraft(
      categoryIDs: criteria.categoryIDs, minPrice: criteria.minPrice?.majorUnitsText ?? "",
      maxPrice: criteria.maxPrice?.majorUnitsText ?? "", onSaleOnly: criteria.onSaleOnly)
    if case .category(let category) = list.source { choices = category.children }
  }

  public var canApply: Bool { draftCriteria != nil }

  public var resultCount: ProductTotal? {
    isCounting || !canApply ? nil : options?.total
  }

  public var priceError: FilterPriceError? {
    switch (input(draft.minPrice), input(draft.maxPrice)) {
    case (.unreadable, _), (_, .unreadable): .unreadable
    case (.amount(let low), .amount(let high)) where low > high: .inverted
    default: nil
    }
  }

  public var isPriceUnavailable: Bool {
    !isCounting && !canApply && priceError == nil
  }

  public var categoryRows: [FilterCategoryRow] {
    let isFull = draft.categoryIDs.count >= catalogProductFilterCategoryIdsMaxItems
    return choices.map { category in
      let count = options.map { options in
        ([category] + category.children).reduce(0) { $0 + (options.categoryCounts[$1.id] ?? 0) }
      }
      let isSelected = draft.categoryIDs.contains(category.id)
      return FilterCategoryRow(
        id: category.id, name: category.name, count: count, isSelected: isSelected,
        isEnabled: isSelected || (count != 0 && !isFull))
    }
  }

  public func open() async {
    recount(delayed: false)
    if case .search = list.source, choices.isEmpty {
      choices = (try? await list.client.categories()) ?? []
    }
    await recountTask?.value
  }

  public func toggleCategory(_ id: String) {
    if let index = draft.categoryIDs.firstIndex(of: id) {
      draft.categoryIDs.remove(at: index)
    } else if draft.categoryIDs.count < catalogProductFilterCategoryIdsMaxItems {
      draft.categoryIDs.append(id)
    }
  }

  public func clear() {
    draft = FilterDraft()
  }

  public func apply() async {
    guard let criteria = draftCriteria else { return }
    await list.apply(criteria)
  }

  private var currencyCode: String? {
    list.priceCurrencyCode ?? options?.minPrice?.currencyCode ?? options?.maxPrice?.currencyCode
      ?? list.criteria.minPrice?.currencyCode ?? list.criteria.maxPrice?.currencyCode
  }

  private enum PriceInput {
    case blank
    case amount(Int64)
    case unreadable
  }

  private var draftCriteria: ProductCriteria? {
    guard priceError == nil else { return nil }
    let minPrice = money(draft.minPrice)
    let maxPrice = money(draft.maxPrice)
    guard minPrice.isKnown, maxPrice.isKnown else { return nil }
    return criteria(minPrice: minPrice.money, maxPrice: maxPrice.money)
  }

  private func criteria(minPrice: Money? = nil, maxPrice: Money? = nil) -> ProductCriteria {
    list.source.normalized(
      ProductCriteria(
        categoryIDs: draft.categoryIDs, minPrice: minPrice, maxPrice: maxPrice,
        onSaleOnly: draft.onSaleOnly, sort: list.criteria.sort))
  }

  private func input(_ text: String) -> PriceInput {
    let text = text.trimmingCharacters(in: .whitespacesAndNewlines)
    if text.isEmpty { return .blank }
    guard text.allSatisfy({ $0.isASCII && $0.isNumber }), let value = Int64(text) else {
      return .unreadable
    }
    if let currencyCode, bookingDecimals[currencyCode] != nil,
      Money(majorUnits: value, currencyCode: currencyCode) == nil
    {
      return .unreadable
    }
    return .amount(value)
  }

  private func money(_ text: String) -> (money: Money?, isKnown: Bool) {
    guard case .amount(let value) = input(text) else { return (nil, true) }
    guard let currencyCode, let money = Money(majorUnits: value, currencyCode: currencyCode)
    else { return (nil, false) }
    return (money, true)
  }

  private func recount(delayed: Bool) {
    generation += 1
    let current = generation
    recountTask?.cancel()
    guard priceError == nil else {
      isCounting = false
      return
    }
    isCounting = true
    recountTask = Task {
      if delayed { try? await sleep(delay) }
      var includesPrices = false
      while current == generation, !includesPrices {
        includesPrices = draftCriteria != nil
        guard let query = list.source.query(draftCriteria ?? criteria()) else { break }
        let result = try? await list.client.productFilterOptions(query)
        guard current == generation else { return }
        options = result
        if draftCriteria == nil { break }
      }
      if current == generation { isCounting = false }
    }
  }
}
