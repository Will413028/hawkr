import HawkrAPI
import Testing

@testable import HawkrUIText

@Suite struct ContractListTests {
  @Test func hasNoTextForUnspecifiedAndUnrecognizedValues() {
    #expect(Hawkr_Seller_V1alpha1_MeasureKind.unspecified.uiText(.zhTw) == nil)
    #expect(Hawkr_Seller_V1alpha1_MeasureKind.UNRECOGNIZED(9999).uiText(.zhTw) == nil)
  }

  @Test func hasNoErrorTextForCanceled() {
    #expect(commonError(.canceled, .zhTw) == nil)
    #expect(commonError(.internalError, .zhTw) != nil)
  }

  @Test func acceptedCategoriesKeepTheContractValues() {
    #expect(
      sellerCreateReportRequestCategory.map(\.rawValue) == [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 13])
  }

  @Test func assessableCategoriesFollowTheContentKind() {
    #expect(assessableFor(.unspecified).isEmpty)
    #expect(assessableFor(.UNRECOGNIZED(9999)).isEmpty)
    #expect(assessableFor(.post).map(\.rawValue) == [4, 7, 8, 9, 10, 11, 12, 14, 15, 16, 17])
    #expect(assessableFor(.product).map(\.rawValue) == [1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 16, 17])
  }
}
