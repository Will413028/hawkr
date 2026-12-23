import Connect
import Foundation

struct TransportErrorHTTPClient: HTTPClientInterface {
  let base: any HTTPClientInterface

  func unary(
    request: HTTPRequest<Data?>,
    onMetrics: @escaping @Sendable (HTTPMetrics) -> Void,
    onResponse: @escaping @Sendable (HTTPResponse) -> Void
  ) -> Cancelable {
    base.unary(request: request, onMetrics: onMetrics) { response in
      onResponse(response.failingOnTransportError())
    }
  }

  func stream(
    request: HTTPRequest<Data?>,
    responseCallbacks: ResponseCallbacks
  ) -> RequestCallbacks<Data> {
    base.stream(request: request, responseCallbacks: responseCallbacks)
  }
}

extension HTTPResponse {
  fileprivate func failingOnTransportError() -> HTTPResponse {
    guard let error, !(error is ConnectError) else { return self }
    let code: Code = (error as? URLError)?.code == .cancelled ? .canceled : .unavailable
    return HTTPResponse(
      code: code,
      headers: [:],
      message: nil,
      trailers: [:],
      error: ConnectError(
        code: code, message: error.localizedDescription, exception: error, details: [],
        metadata: [:]),
      tracingInfo: tracingInfo
    )
  }
}
