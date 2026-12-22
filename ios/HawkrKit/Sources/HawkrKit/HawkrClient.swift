import Connect
import Foundation
import HawkrAPI

public enum HawkrError: Error, Equatable {
  case transport
  case server(Code)

  init(_ error: ConnectError) {
    self = error.exception is URLError ? .transport : .server(error.code)
  }
}

public struct HawkrClient: Sendable {
  private let language: String
  private let discovery: Hawkr_Discovery_V1alpha1_DiscoveryPublicServiceClient

  public init(
    baseURL: URL,
    language: String,
    httpClient: any HTTPClientInterface = URLSessionHTTPClient()
  ) {
    let config = ProtocolClientConfig(
      host: baseURL.absoluteString,
      networkProtocol: .connect,
      codec: ProtoCodec(),
      unaryGET: .alwaysEnabled
    )
    self.language = language
    self.discovery = Hawkr_Discovery_V1alpha1_DiscoveryPublicServiceClient(
      client: ProtocolClient(
        httpClient: TransportErrorHTTPClient(base: httpClient), config: config))
  }

  public func homeFeed() async throws -> HomeFeed {
    let response = await discovery.listHomeBlocks(request: .init(), headers: headers)
    switch response.result {
    case .success(let message):
      return HomeFeed(blocks: message.blocks.map(HomeBlock.init), isPartial: message.partial)
    case .failure(let error):
      throw HawkrError(error)
    }
  }

  private var headers: Headers {
    ["accept-language": [language]]
  }
}

extension HomeBlock {
  init(_ block: Hawkr_Discovery_V1alpha1_HomeBlock) {
    let kind: Kind =
      switch block.kind {
      case .collection: .collection
      case .recommendedSellers: .recommendedSellers
      case .posts: .posts
      case .unspecified, .UNRECOGNIZED: .unknown
      }
    self.init(position: Int(block.position), kind: kind, title: block.title)
  }
}
