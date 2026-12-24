#if DEBUG
  import Connect
  import Foundation
  import HawkrAPI
  import SwiftProtobuf

  public final class FixedResponseHTTPClient: HTTPClientInterface, @unchecked Sendable {
    public enum ConfigurationError: Error, Equatable {
      case notAnObject
      case unsupportedPath(String)
      case emptySequence(String)
    }

    private let lock = NSLock()
    private var responses: [String: [HTTPResponse]]

    public init(json: String) throws {
      guard
        let object = try JSONSerialization.jsonObject(with: Data(json.utf8)) as? [String: Any]
      else { throw ConfigurationError.notAnObject }
      var responses: [String: [HTTPResponse]] = [:]
      for (path, value) in object {
        guard let type = fixedResponseTypes[path] else {
          throw ConfigurationError.unsupportedPath(path)
        }
        let items = value as? [Any] ?? [value]
        guard !items.isEmpty else { throw ConfigurationError.emptySequence(path) }
        responses[path] = try items.map { item in
          let data = try JSONSerialization.data(withJSONObject: item)
          return HTTPResponse(
            code: .ok,
            headers: ["content-type": ["application/proto"]],
            message: try type.init(jsonUTF8Data: data).serializedData(),
            trailers: [:],
            error: nil,
            tracingInfo: .init(httpStatus: 200)
          )
        }
      }
      self.responses = responses
    }

    public func unary(
      request: HTTPRequest<Data?>,
      onMetrics: @escaping @Sendable (HTTPMetrics) -> Void,
      onResponse: @escaping @Sendable (HTTPResponse) -> Void
    ) -> Cancelable {
      onResponse(next(request.url.pathComponents.suffix(2).joined(separator: "/")))
      return Cancelable {}
    }

    public func stream(
      request: HTTPRequest<Data?>,
      responseCallbacks: ResponseCallbacks
    ) -> RequestCallbacks<Data> {
      RequestCallbacks(cancel: {}, sendData: { _ in }, sendClose: {})
    }

    private func next(_ path: String) -> HTTPResponse {
      lock.withLock {
        guard let queue = responses[path], let first = queue.first else {
          return HTTPResponse(
            code: .unavailable,
            headers: ["content-type": ["application/json"]],
            message: Data(#"{"code":"unavailable"}"#.utf8),
            trailers: [:],
            error: nil,
            tracingInfo: .init(httpStatus: 503)
          )
        }
        if queue.count > 1 { responses[path] = Array(queue.dropFirst()) }
        return first
      }
    }
  }

  private let fixedResponseTypes: [String: any SwiftProtobuf.Message.Type] = [
    "hawkr.buyer.v1alpha1.BuyerAppService/GetProfile":
      Hawkr_Buyer_V1alpha1_GetProfileResponse.self,
    "hawkr.catalog.v1alpha1.CatalogPublicService/GetProductFilterOptions":
      Hawkr_Catalog_V1alpha1_GetProductFilterOptionsResponse.self,
    "hawkr.catalog.v1alpha1.CatalogPublicService/ListCategories":
      Hawkr_Catalog_V1alpha1_ListCategoriesResponse.self,
    "hawkr.catalog.v1alpha1.CatalogPublicService/ListCollectionProducts":
      Hawkr_Catalog_V1alpha1_ListCollectionProductsResponse.self,
    "hawkr.catalog.v1alpha1.CatalogPublicService/SearchProducts":
      Hawkr_Catalog_V1alpha1_SearchProductsResponse.self,
    "hawkr.catalog.v1alpha1.CatalogPublicService/SuggestProductNames":
      Hawkr_Catalog_V1alpha1_SuggestProductNamesResponse.self,
    "hawkr.catalog.v1alpha1.CatalogPublicService/SuggestTrendingHashtags":
      Hawkr_Catalog_V1alpha1_SuggestTrendingHashtagsResponse.self,
    "hawkr.content.v1alpha1.ContentPublicService/ListLiveBanners":
      Hawkr_Content_V1alpha1_ListLiveBannersResponse.self,
    "hawkr.discovery.v1alpha1.DiscoveryPublicService/ListHomeBlocks":
      Hawkr_Discovery_V1alpha1_ListHomeBlocksResponse.self,
    "hawkr.discovery.v1alpha1.DiscoveryPublicService/SuggestRecommendedSellers":
      Hawkr_Discovery_V1alpha1_SuggestRecommendedSellersResponse.self,
    "hawkr.identity.v1alpha1.IdentityAppService/GetSession":
      Hawkr_Identity_V1alpha1_GetSessionResponse.self,
    "hawkr.identity.v1alpha1.IdentityAppService/SignOut":
      Hawkr_Identity_V1alpha1_SignOutResponse.self,
  ]
#endif
