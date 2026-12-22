#if DEBUG
  import Connect
  import Foundation
  import HawkrAPI

  public final class FixedResponseHTTPClient: HTTPClientInterface {
    private let response: HTTPResponse

    public init(homeBlocksJSON: String) throws {
      let message = try Hawkr_Discovery_V1alpha1_ListHomeBlocksResponse(jsonString: homeBlocksJSON)
      response = HTTPResponse(
        code: .ok,
        headers: ["content-type": ["application/proto"]],
        message: try message.serializedData(),
        trailers: [:],
        error: nil,
        tracingInfo: .init(httpStatus: 200)
      )
    }

    public func unary(
      request: HTTPRequest<Data?>,
      onMetrics: @escaping @Sendable (HTTPMetrics) -> Void,
      onResponse: @escaping @Sendable (HTTPResponse) -> Void
    ) -> Cancelable {
      onResponse(response)
      return Cancelable {}
    }

    public func stream(
      request: HTTPRequest<Data?>,
      responseCallbacks: ResponseCallbacks
    ) -> RequestCallbacks<Data> {
      RequestCallbacks(cancel: {}, sendData: { _ in }, sendClose: {})
    }
  }
#endif
