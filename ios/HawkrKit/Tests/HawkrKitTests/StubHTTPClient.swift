import Connect
import Foundation
import HawkrAPI

final class StubHTTPClient: HTTPClientInterface, @unchecked Sendable {
  private let lock = NSLock()
  private var recorded: [HTTPRequest<Data?>] = []
  private let response: HTTPResponse

  var requests: [HTTPRequest<Data?>] {
    lock.withLock { recorded }
  }

  init(response: HTTPResponse) {
    self.response = response
  }

  static func ok(_ message: Hawkr_Discovery_V1alpha1_ListHomeBlocksResponse) throws
    -> StubHTTPClient
  {
    StubHTTPClient(
      response: HTTPResponse(
        code: .ok,
        headers: ["content-type": ["application/proto"]],
        message: try message.serializedData(),
        trailers: [:],
        error: nil,
        tracingInfo: .init(httpStatus: 200)
      )
    )
  }

  static func droppedBody(encoding: Headers) -> StubHTTPClient {
    StubHTTPClient(
      response: HTTPResponse(
        code: .ok,
        headers: ["content-type": ["application/proto"]].merging(encoding) { $1 },
        message: nil,
        trailers: [:],
        error: URLError(.networkConnectionLost),
        tracingInfo: .init(httpStatus: 200)
      )
    )
  }

  static func failure(httpStatus: Int, json: String) -> StubHTTPClient {
    StubHTTPClient(
      response: HTTPResponse(
        code: Code.fromHTTPStatus(httpStatus),
        headers: ["content-type": ["application/json"]],
        message: Data(json.utf8),
        trailers: [:],
        error: nil,
        tracingInfo: .init(httpStatus: httpStatus)
      )
    )
  }

  func unary(
    request: HTTPRequest<Data?>,
    onMetrics: @escaping @Sendable (HTTPMetrics) -> Void,
    onResponse: @escaping @Sendable (HTTPResponse) -> Void
  ) -> Cancelable {
    lock.withLock { recorded.append(request) }
    onResponse(response)
    return Cancelable {}
  }

  func stream(
    request: HTTPRequest<Data?>,
    responseCallbacks: ResponseCallbacks
  ) -> RequestCallbacks<Data> {
    RequestCallbacks(cancel: {}, sendData: { _ in }, sendClose: {})
  }
}

func block(
  _ position: Int32,
  _ kind: Hawkr_Discovery_V1alpha1_HomeBlockKind,
  _ title: String
) -> Hawkr_Discovery_V1alpha1_HomeBlock {
  var block = Hawkr_Discovery_V1alpha1_HomeBlock()
  block.position = position
  block.kind = kind
  block.title = title
  return block
}

func response(
  _ blocks: [Hawkr_Discovery_V1alpha1_HomeBlock],
  partial: Bool = false
) -> Hawkr_Discovery_V1alpha1_ListHomeBlocksResponse {
  var response = Hawkr_Discovery_V1alpha1_ListHomeBlocksResponse()
  response.blocks = blocks
  response.partial = partial
  return response
}
