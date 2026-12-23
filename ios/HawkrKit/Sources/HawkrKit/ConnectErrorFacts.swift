import Connect
import Foundation
import HawkrAPI
import SwiftProtobuf

extension ErrorFacts {
  init(_ error: ConnectError, idempotency: IdempotencyLevel, request: (any ProtobufMessage)?) {
    let infos: [Google_Rpc_ErrorInfo] = error.unpackedDetails()
    let texts: [Google_Rpc_LocalizedMessage] = error.unpackedDetails()
    let badRequests: [Google_Rpc_BadRequest] = error.unpackedDetails()
    let retries: [Google_Rpc_RetryInfo] = error.unpackedDetails()
    let info = infos.first
    self.init(
      code: error.code,
      noResponse: error.exception is URLError,
      idempotency: idempotency,
      hasRequestID: request.map(carriesRequestID) ?? false,
      reason: info?.reason,
      reasonDomain: info?.domain,
      metadata: info.flatMap { $0.domain == errorDomain ? $0.metadata : nil } ?? [:],
      localizedMessage: texts.first?.message,
      fieldErrors: badRequests.flatMap(\.fieldViolations).map {
        FieldError(
          field: $0.field,
          message: $0.hasLocalizedMessage ? $0.localizedMessage.message : nil)
      },
      retryDelayMilliseconds: retries.first.flatMap {
        $0.hasRetryDelay ? milliseconds($0.retryDelay) : nil
      }
    )
  }
}

private func milliseconds(_ duration: SwiftProtobuf.Google_Protobuf_Duration) -> Int {
  let limit: Int64 = 315_576_000_000
  let seconds = min(max(duration.seconds, -limit), limit)
  return Int(seconds) * 1000 + Int(duration.nanos) / 1_000_000
}

private func carriesRequestID(_ request: any ProtobufMessage) -> Bool {
  var options = JSONEncodingOptions()
  options.preserveProtoFieldNames = true
  guard let json = try? request.jsonString(options: options),
    let object = try? JSONSerialization.jsonObject(with: Data(json.utf8)) as? [String: Any]
  else { return false }
  return object["request_id"] != nil
}
