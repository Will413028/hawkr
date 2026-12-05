import 'package:flutter_test/flutter_test.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.connect.client.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.connect.spec.dart'
    show CouponAppService;
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart' as pb;
import 'package:hawkr_api/testing.dart';
import 'package:hawkr_api/transport.dart' show Code, ConnectException;
import 'package:protobuf/well_known_types/google/protobuf/timestamp.pb.dart';

import 'package:hawkr_seller/features/coupon/data/coupon_form_model.dart';
import 'package:hawkr_seller/features/coupon/data/coupon_repository.dart';

void main() {
  test('lists campaigns through page tokens and maps campaign data', () async {
    final requests = <pb.ListCampaignsRequest>[];
    final repository = _repository(
      FakeTransportBuilder().unary(CouponAppService.listCampaigns, (
        request,
        _,
      ) {
        requests.add(request);
        final campaignId = request.pageToken.isEmpty ? 'first' : 'second';
        return pb.ListCampaignsResponse(
          campaigns: [
            pb.SellerCampaign(
              campaign: pb.Campaign(
                id: campaignId,
                title: '活動 $campaignId',
                cash: pb.CashDiscount(amount: _int64(250)),
                thresholdAmount: _int64(1000),
                startTime: Timestamp.fromDateTime(DateTime.utc(2026, 1, 1)),
                endTime: Timestamp.fromDateTime(DateTime.utc(2026, 12, 31)),
              ),
              status: pb.CampaignStatus.CAMPAIGN_STATUS_ACTIVE,
              totalIssueLimit: 20,
              issuedCount: 3,
            ),
          ],
          nextPageToken: request.pageToken.isEmpty ? 'next' : '',
        );
      }),
    );

    final coupons = await repository.getSellerCoupons(
      status: pb.CampaignStatus.CAMPAIGN_STATUS_ACTIVE,
    );

    expect(requests.map((request) => request.pageToken), ['', 'next']);
    expect(requests.every((request) => request.pageSize == 100), isTrue);
    expect(
      requests.every(
        (request) => request.status == pb.CampaignStatus.CAMPAIGN_STATUS_ACTIVE,
      ),
      isTrue,
    );
    expect(coupons.map((coupon) => coupon.templateId), ['first', 'second']);
    expect(coupons.first.title, '活動 first');
    expect(coupons.first.type, pb.DiscountType.DISCOUNT_TYPE_CASH);
    expect(coupons.first.discountAmount, '250');
    expect(coupons.first.thresholdAmount, '1000');
    expect(coupons.first.status, 'UNUSED');
    expect(coupons.first.issuedCount, '3');
    expect(coupons.first.totalIssueLimit, '20');
  });

  test('maps campaign detail voucher counts', () async {
    final repository = _repository(
      FakeTransportBuilder().unary(CouponAppService.getCampaign, (request, _) {
        expect(request.campaignId, 'campaign-42');
        return pb.GetCampaignResponse(
          campaign: pb.SellerCampaign(
            campaign: pb.Campaign(
              id: 'campaign-42',
              title: '百分比活動',
              percent: pb.PercentDiscount(percent: 15, maxAmount: _int64(500)),
              targetType: pb.TargetType.TARGET_TYPE_DESIGNATED,
            ),
            status: pb.CampaignStatus.CAMPAIGN_STATUS_ENDED,
          ),
          availableCount: 3,
          lockedCount: 2,
          redeemedCount: 4,
          voidedCount: 1,
        );
      }),
    );

    final detail = await repository.getCouponDetail('campaign-42');

    expect(detail.campaign.templateId, 'campaign-42');
    expect(detail.campaign.type, pb.DiscountType.DISCOUNT_TYPE_PERCENT);
    expect(detail.campaign.discountPercent, '15');
    expect(detail.campaign.maxDiscountAmount, '500');
    expect(detail.campaign.status, 'REVOKED');
    expect(detail.reservedCount, 5);
    expect(detail.usedCount, 4);
  });

  test('creates campaign with its threshold amount', () async {
    pb.CreateCampaignRequest? sentRequest;
    final repository = _repository(
      FakeTransportBuilder().unary(CouponAppService.createCampaign, (
        request,
        _,
      ) {
        sentRequest = request;
        return pb.CreateCampaignResponse(
          campaign: pb.SellerCampaign(
            campaign: pb.Campaign(
              id: 'created-campaign',
              title: request.campaign.title,
              cash: request.campaign.cash,
              thresholdAmount: request.campaign.thresholdAmount,
            ),
            status: pb.CampaignStatus.CAMPAIGN_STATUS_ACTIVE,
          ),
        );
      }),
    );
    final input = CouponFormModel(
      title: '門檻活動',
      discountType: pb.DiscountType.DISCOUNT_TYPE_CASH,
      discountValue: '100',
      thresholdAmount: '1800',
      maxDiscountAmount: '',
      targetType: pb.TargetType.TARGET_TYPE_ALL,
      startTime: DateTime.utc(2026, 1, 1),
      endDate: DateTime.utc(2026, 12, 31),
      hasEndDate: true,
    ).toCampaignInput();

    final created = await repository.createCoupon(input);

    expect(sentRequest!.campaign.thresholdAmount, _int64(1800));
    expect(sentRequest!.campaign.hasThresholdAmount(), isTrue);
    expect(created.templateId, 'created-campaign');
  });

  test('creates percent campaign with its max discount amount', () async {
    pb.CreateCampaignRequest? sentRequest;
    final repository = _repository(
      FakeTransportBuilder().unary(CouponAppService.createCampaign, (
        request,
        _,
      ) {
        sentRequest = request;
        return pb.CreateCampaignResponse(
          campaign: pb.SellerCampaign(
            campaign: pb.Campaign(
              id: 'created-campaign',
              title: request.campaign.title,
              percent: request.campaign.percent,
              thresholdAmount: request.campaign.thresholdAmount,
            ),
            status: pb.CampaignStatus.CAMPAIGN_STATUS_ACTIVE,
          ),
        );
      }),
    );
    final input = CouponFormModel(
      title: '百分比活動',
      discountType: pb.DiscountType.DISCOUNT_TYPE_PERCENT,
      discountValue: '15',
      thresholdAmount: '1000',
      maxDiscountAmount: '500',
      targetType: pb.TargetType.TARGET_TYPE_ALL,
      startTime: DateTime.utc(2026, 1, 1),
      endDate: DateTime.utc(2026, 12, 31),
      hasEndDate: true,
    ).toCampaignInput();

    await repository.createCoupon(input);

    expect(sentRequest!.campaign.percent.percent, 15);
    expect(sentRequest!.campaign.percent.maxAmount, _int64(500));
  });

  test('ends the requested campaign id', () async {
    pb.EndCampaignRequest? sentRequest;
    final repository = _repository(
      FakeTransportBuilder().unary(CouponAppService.endCampaign, (request, _) {
        sentRequest = request;
        return pb.EndCampaignResponse();
      }),
    );

    final ended = await repository.deleteCoupon('campaign-42');

    expect(ended, isTrue);
    expect(sentRequest!.campaignId, 'campaign-42');
  });

  test('preserves ConnectException for UI error localization', () async {
    final expected = ConnectException(Code.unavailable, 'service unavailable');
    final repository = _repository(
      FakeTransportBuilder().unary(
        CouponAppService.listCampaigns,
        (_, _) => throw expected,
      ),
    );

    await expectLater(repository.getSellerCoupons(), throwsA(same(expected)));
  });
}

CouponRepository _repository(FakeTransportBuilder builder) =>
    CouponRepository(client: CouponAppServiceClient(builder.build()));

dynamic _int64(int value) => pb.CampaignInput().thresholdAmount + value;
