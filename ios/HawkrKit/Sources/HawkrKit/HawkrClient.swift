import Connect
import Foundation
import HawkrAPI

public struct HawkrClient: Sendable {
  private let discovery: Hawkr_Discovery_V1alpha1_DiscoveryPublicServiceClient

  public init(
    baseURL: URL,
    language: String,
    httpClient: any HTTPClientInterface = URLSessionHTTPClient(),
    token: @escaping @Sendable () async -> String? = { nil },
    timeout: TimeInterval = 15,
    sleep: @escaping @Sendable (Duration) async throws -> Void = { try await Task.sleep(for: $0) },
    jitter: @escaping @Sendable () -> Double = { Double.random(in: 0..<1) }
  ) {
    let transport = TransportErrorHTTPClient(base: httpClient)
    self.discovery = Hawkr_Discovery_V1alpha1_DiscoveryPublicServiceClient(
      client: RetryingClient(
        base: { remaining in
          ProtocolClient(
            httpClient: transport,
            config: ProtocolClientConfig(
              host: baseURL.absoluteString,
              networkProtocol: .connect,
              codec: ProtoCodec(),
              unaryGET: .alwaysEnabled,
              timeout: remaining
            ))
        },
        timeout: timeout, language: language, token: token, sleep: sleep, jitter: jitter))
  }

  public func homeFeed() async throws -> HomeFeed {
    let response = await discovery.listHomeBlocks(request: .init(), headers: [:])
    switch response.result {
    case .success(let message):
      return HomeFeed(blocks: message.blocks.map(HomeBlock.init), isPartial: message.partial)
    case .failure(let error):
      throw error.exception as? HawkrError ?? error
    }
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
