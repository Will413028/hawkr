import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.connect.client.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart' as pb;
import 'package:riverpod_annotation/riverpod_annotation.dart';

import '../../../core/networking/connect_provider.dart';
import '../../../shared/utils/hk_log.dart';
import 'coupon_model.dart';

part 'coupon_repository.g.dart';

class CouponRepository {
  CouponRepository({required CouponAppServiceClient client}) : _client = client;

  final CouponAppServiceClient _client;

  Future<List<Coupon>> getSellerCoupons({pb.CampaignStatus? status}) async {
    return _withErrorLog(() async {
      final campaigns = <Coupon>[];
      var pageToken = '';
      do {
        final response = await _client.listCampaigns(
          pb.ListCampaignsRequest(
            pageSize: 100,
            pageToken: pageToken,
            status: status,
          ),
        );
        campaigns.addAll(response.campaigns.map(_mapSellerCampaign));
        pageToken = response.nextPageToken;
      } while (pageToken.isNotEmpty);
      return campaigns;
    });
  }

  Future<CouponCampaignDetail> getCouponDetail(String campaignId) async {
    return _withErrorLog(() async {
      final response = await _client.getCampaign(
        pb.GetCampaignRequest(campaignId: campaignId),
      );
      return CouponCampaignDetail(
        campaign: _mapSellerCampaign(response.campaign),
        reservedCount: response.availableCount + response.lockedCount,
        usedCount: response.redeemedCount,
      );
    });
  }

  Future<Coupon> createCoupon(pb.CampaignInput campaign) async {
    return _withErrorLog(() async {
      final response = await _client.createCampaign(
        pb.CreateCampaignRequest(campaign: campaign),
      );
      return _mapSellerCampaign(response.campaign);
    });
  }

  Future<bool> deleteCoupon(String campaignId) async {
    if (campaignId.isEmpty) return false;
    return _withErrorLog(() async {
      await _client.endCampaign(pb.EndCampaignRequest(campaignId: campaignId));
      return true;
    });
  }

  Future<T> _withErrorLog<T>(Future<T> Function() request) async {
    try {
      return await request();
    } on Object catch (error, stackTrace) {
      HKLog.logE('[Coupon] Connect request failed', error, stackTrace);
      rethrow;
    }
  }

  static Coupon _mapSellerCampaign(pb.SellerCampaign sellerCampaign) {
    final campaign = sellerCampaign.campaign;
    final cash = campaign.whichDiscount() == pb.Campaign_Discount.cash;
    final percent = campaign.whichDiscount() == pb.Campaign_Discount.percent;
    final discountType = switch (campaign.whichDiscount()) {
      pb.Campaign_Discount.cash => pb.DiscountType.DISCOUNT_TYPE_CASH,
      pb.Campaign_Discount.percent => pb.DiscountType.DISCOUNT_TYPE_PERCENT,
      _ => pb.DiscountType.DISCOUNT_TYPE_UNSPECIFIED,
    };
    final status = sellerCampaign.expired
        ? 'EXPIRED'
        : switch (sellerCampaign.status) {
            pb.CampaignStatus.CAMPAIGN_STATUS_ACTIVE => 'UNUSED',
            pb.CampaignStatus.CAMPAIGN_STATUS_ENDED => 'REVOKED',
            pb.CampaignStatus.CAMPAIGN_STATUS_DRAFT => 'DRAFT',
            _ => '',
          };

    return Coupon(
      templateId: campaign.id,
      title: campaign.title,
      type: discountType,
      status: status,
      discountAmount: cash ? campaign.cash.amount.toString() : null,
      discountPercent: percent ? '${campaign.percent.percent}' : null,
      thresholdAmount: campaign.thresholdAmount.toString(),
      maxDiscountAmount: percent ? campaign.percent.maxAmount.toString() : null,
      startAt: campaign.hasStartTime()
          ? campaign.startTime.toDateTime().toIso8601String()
          : null,
      endAt: campaign.hasEndTime()
          ? campaign.endTime.toDateTime().toIso8601String()
          : null,
      issuedCount: '${sellerCampaign.issuedCount}',
      totalIssueLimit: sellerCampaign.hasTotalIssueLimit()
          ? '${sellerCampaign.totalIssueLimit}'
          : null,
      createdAt: sellerCampaign.hasCreateTime()
          ? sellerCampaign.createTime.toDateTime().toIso8601String()
          : null,
    );
  }
}

@riverpod
CouponRepository couponRepository(Ref ref) =>
    CouponRepository(client: ref.watch(couponClientProvider));
