import Connect
import Foundation
import HawkrAPI
import SwiftProtobuf

@testable import HawkrKit

final class Gate: @unchecked Sendable {
  private let lock = NSLock()
  private var held: [CheckedContinuation<Void, Never>?] = []
  private var waiters: [(count: Int, continuation: CheckedContinuation<Void, Never>)] = []

  func wait() async {
    await withCheckedContinuation { continuation in
      let ready = lock.withLock {
        held.append(continuation)
        return take()
      }
      for waiter in ready { waiter.resume() }
    }
  }

  func reached(_ count: Int) async {
    await withCheckedContinuation { continuation in
      let ready = lock.withLock {
        waiters.append((count, continuation))
        return take()
      }
      for waiter in ready { waiter.resume() }
    }
  }

  func open(_ index: Int) {
    let continuation = lock.withLock {
      defer { held[index] = nil }
      return held[index]
    }
    continuation?.resume()
  }

  private func take() -> [CheckedContinuation<Void, Never>] {
    let ready = waiters.filter { $0.count <= held.count }.map(\.continuation)
    waiters.removeAll { $0.count <= held.count }
    return ready
  }
}

final class TestServer: HTTPClientInterface, @unchecked Sendable {
  private typealias Reply = @Sendable (HTTPResponse) -> Void

  private let lock = NSLock()
  private var queued: [String: [HTTPResponse]] = [:]
  private var holding: Set<String> = []
  private var pending: [String: [Reply]] = [:]
  private var recorded: [(method: String, request: HTTPRequest<Data?>)] = []
  private var waiters:
    [(method: String, count: Int, continuation: CheckedContinuation<Void, Never>)] = []

  func on(_ method: String, _ responses: HTTPResponse...) {
    lock.withLock {
      queued[method] = responses
      holding.remove(method)
    }
  }

  func hold(_ method: String) {
    _ = lock.withLock { holding.insert(method) }
  }

  func release(_ method: String, _ index: Int, _ response: HTTPResponse) {
    let reply = lock.withLock { pending[method]![index] }
    reply(response)
  }

  func count(_ method: String) -> Int {
    lock.withLock { recorded.count { $0.method == method } }
  }

  func headers(_ method: String) -> [Headers] {
    lock.withLock { recorded.filter { $0.method == method }.map(\.request.headers) }
  }

  func reached(_ method: String, _ count: Int) async {
    await withCheckedContinuation { continuation in
      let done = lock.withLock {
        if recorded.count(where: { $0.method == method }) >= count { return true }
        waiters.append((method, count, continuation))
        return false
      }
      if done { continuation.resume() }
    }
  }

  func requests<Request: SwiftProtobuf.Message>(_ method: String, as: Request.Type) throws
    -> [Request]
  {
    let matching = lock.withLock { recorded.filter { $0.method == method }.map(\.request) }
    return try matching.map { request in
      let items = URLComponents(url: request.url, resolvingAgainstBaseURL: false)?.queryItems
      guard let encoded = items?.first(where: { $0.name == "message" })?.value else {
        return try Request(serializedBytes: request.message ?? Data())
      }
      var base64 = encoded.replacingOccurrences(of: "-", with: "+")
        .replacingOccurrences(of: "_", with: "/")
      base64 += String(repeating: "=", count: (4 - base64.count % 4) % 4)
      return try Request(serializedBytes: Data(base64Encoded: base64)!)
    }
  }

  func unary(
    request: HTTPRequest<Data?>,
    onMetrics: @escaping @Sendable (HTTPMetrics) -> Void,
    onResponse: @escaping @Sendable (HTTPResponse) -> Void
  ) -> Cancelable {
    let method = request.url.lastPathComponent
    let (response, ready) = lock.withLock {
      () -> (HTTPResponse?, [CheckedContinuation<Void, Never>]) in
      recorded.append((method, request))
      let arrived = recorded.count { $0.method == method }
      let ready = waiters.filter { $0.method == method && $0.count <= arrived }.map(\.continuation)
      waiters.removeAll { $0.method == method && $0.count <= arrived }
      if holding.contains(method) {
        pending[method, default: []].append(onResponse)
        return (nil, ready)
      }
      guard let queue = queued[method], let first = queue.first else {
        return (.failed("unimplemented", status: 501), ready)
      }
      if queue.count > 1 { queued[method] = Array(queue.dropFirst()) }
      return (first, ready)
    }
    if let response { onResponse(response) }
    for waiter in ready { waiter.resume() }
    return Cancelable {}
  }

  func stream(
    request: HTTPRequest<Data?>,
    responseCallbacks: ResponseCallbacks
  ) -> RequestCallbacks<Data> {
    RequestCallbacks(cancel: {}, sendData: { _ in }, sendClose: {})
  }

  var client: HawkrClient {
    HawkrClient(
      baseURL: URL(string: "http://hawkr.test")!, language: "zh-TW", appVersion: "1.2.0",
      httpClient: self,
      sleep: { _ in })
  }
}

extension HTTPResponse {
  static func message(_ message: some SwiftProtobuf.Message) -> HTTPResponse {
    HTTPResponse(
      code: .ok,
      headers: ["content-type": ["application/proto"]],
      message: try! message.serializedData(),
      trailers: [:],
      error: nil,
      tracingInfo: .init(httpStatus: 200)
    )
  }

  static func failed(_ code: String = "internal", status: Int = 500, details: String = "")
    -> HTTPResponse
  {
    HTTPResponse(
      code: Code.fromHTTPStatus(status),
      headers: ["content-type": ["application/json"]],
      message: Data(#"{"code":"\#(code)","message":"failed","details":[\#(details)]}"#.utf8),
      trailers: [:],
      error: nil,
      tracingInfo: .init(httpStatus: status)
    )
  }

  static func invalidField(_ field: String) -> HTTPResponse {
    var violation = Google_Rpc_BadRequest.FieldViolation()
    violation.field = field
    var badRequest = Google_Rpc_BadRequest()
    badRequest.fieldViolations = [violation]
    let value = try! badRequest.serializedData().base64EncodedString()
    return .failed(
      "invalid_argument", status: 400,
      details: #"{"type":"google.rpc.BadRequest","value":"\#(value)"}"#)
  }
}

func money(_ units: Int64, _ currency: String = "TWD") -> Google_Type_Money {
  var money = Google_Type_Money()
  money.currencyCode = currency
  money.units = units
  return money
}

func product(_ id: String, price: Int64 = 100) -> Hawkr_Catalog_V1alpha1_ProductSummary {
  var product = Hawkr_Catalog_V1alpha1_ProductSummary()
  product.id = id
  product.title = id
  product.minPrice = money(price)
  product.maxPrice = money(price)
  product.availability = .inStock
  return product
}

func productPage(
  _ ids: [String], next: String = "", total: Int32 = 10, lowerBound: Bool = false
) -> HTTPResponse {
  var response = Hawkr_Catalog_V1alpha1_SearchProductsResponse()
  response.products = ids.map { product($0) }
  response.nextPageToken = next
  response.totalSize = total
  response.totalSizeIsLowerBound = lowerBound
  response.priceFilterCurrencyCode = "TWD"
  return .message(response)
}

func category(_ id: String, _ children: [Hawkr_Catalog_V1alpha1_Category] = [])
  -> Hawkr_Catalog_V1alpha1_Category
{
  var category = Hawkr_Catalog_V1alpha1_Category()
  category.id = id
  category.name = "name-\(id)"
  category.children = children
  return category
}

func categoryList(_ categories: [Hawkr_Catalog_V1alpha1_Category]) -> HTTPResponse {
  var response = Hawkr_Catalog_V1alpha1_ListCategoriesResponse()
  response.categories = categories
  return .message(response)
}

func filterOptions(
  _ counts: [String: Int32] = [:], total: Int32 = 0, onSale: Int32 = 0, lowerBound: Bool = false
) -> HTTPResponse {
  var response = Hawkr_Catalog_V1alpha1_GetProductFilterOptionsResponse()
  response.categories = counts.map { id, count in
    var option = Hawkr_Catalog_V1alpha1_CategoryFilterOption()
    option.categoryID = id
    option.productCount = count
    return option
  }
  response.totalSize = total
  response.totalSizeIsLowerBound = lowerBound
  response.onSaleProductCount = onSale
  response.minPrice = money(190)
  response.maxPrice = money(3980)
  return .message(response)
}
