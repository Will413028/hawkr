import 'package:hawkr_api/gen/hawkr/common/v1alpha1/policy_category.pbenum.dart';
import 'package:hawkr_api/gen/hawkr/seller/v1alpha1/seller.pbenum.dart';
import 'package:hawkr_ui_text/hawkr_ui_text.dart';
import 'package:test/test.dart';

void main() {
  const community = [
    PolicyCategory.POLICY_CATEGORY_SPAM,
    PolicyCategory.POLICY_CATEGORY_HARASSMENT,
    PolicyCategory.POLICY_CATEGORY_HATE,
    PolicyCategory.POLICY_CATEGORY_SEXUAL_CONTENT,
  ];

  test('清單沒有 UNSPECIFIED 與重複', () {
    for (final list in [
      sellerCreateReportRequestCategory,
      moderationSubmitReportRequestCategory,
    ]) {
      expect(list, isNot(contains(PolicyCategory.POLICY_CATEGORY_UNSPECIFIED)));
      expect(list.toSet().length, list.length);
    }
  });

  test('店家檢舉 12 個且不含社群的四個與 PLATFORM_ABUSE', () {
    expect(sellerCreateReportRequestCategory, hasLength(12));
    for (final c in [
      ...community,
      PolicyCategory.POLICY_CATEGORY_PLATFORM_ABUSE,
    ]) {
      expect(sellerCreateReportRequestCategory, isNot(contains(c)));
    }
  });

  test('社群檢舉 8 個，含社群的四個', () {
    expect(moderationSubmitReportRequestCategory, hasLength(8));
    expect(moderationSubmitReportRequestCategory, containsAll(community));
  });

  test('內容種類適用表由 policy category 生成', () {
    expect(storeAssessableCategories, hasLength(12));
    expect(communityAssessableCategories, hasLength(11));
    for (final kind in [
      ContentKind.CONTENT_KIND_POST,
      ContentKind.CONTENT_KIND_COMMENT,
      ContentKind.CONTENT_KIND_FORUM_ENTRY,
      ContentKind.CONTENT_KIND_CHAT_MESSAGE,
      ContentKind.CONTENT_KIND_REVIEW_REPLY,
    ]) {
      expect(assessableFor(kind), communityAssessableCategories);
    }
    expect(
      assessableFor(ContentKind.CONTENT_KIND_PRODUCT),
      containsAll([
        PolicyCategory.POLICY_CATEGORY_FOOD_SAFETY,
        PolicyCategory.POLICY_CATEGORY_PROHIBITED_GOODS,
        PolicyCategory.POLICY_CATEGORY_UNLICENSED_SALE,
        PolicyCategory.POLICY_CATEGORY_MISLEADING_INFO,
        PolicyCategory.POLICY_CATEGORY_FAKE_CERTIFICATION,
        PolicyCategory.POLICY_CATEGORY_COUNTERFEIT,
        PolicyCategory.POLICY_CATEGORY_IP_INFRINGEMENT,
        PolicyCategory.POLICY_CATEGORY_FRAUD,
        PolicyCategory.POLICY_CATEGORY_OFF_PLATFORM_TRADE,
        PolicyCategory.POLICY_CATEGORY_IMPERSONATION,
        PolicyCategory.POLICY_CATEGORY_HATE,
        PolicyCategory.POLICY_CATEGORY_SEXUAL_CONTENT,
      ]),
    );
    expect(assessableFor(ContentKind.CONTENT_KIND_UNSPECIFIED), isEmpty);
  });
}
