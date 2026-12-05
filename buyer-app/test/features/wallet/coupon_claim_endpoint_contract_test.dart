import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.connect.client.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';
import 'package:hawkr_buyer/features/wallet/data/coupon_repository.dart';
import 'package:flutter_test/flutter_test.dart';

import '../../support/recording_coupon_transport.dart';

void main() {
  test('領券 RPC 使用 campaign_id，並回傳新建立的 voucher', () async {
    final transport = RecordingCouponTransport(
      responses: [
        ClaimCouponResponse(
          voucher: Voucher(
            id: 'voucher-17',
            campaign: Campaign(id: 'campaign-42'),
          ),
        ),
      ],
    );
    final repository = CouponRepository(
      CouponAppServiceClient(transport.build()),
    );

    final voucher = await repository.claimCoupon('campaign-42');

    expect(voucher.id, 'voucher-17');
    expect(voucher.campaign.id, 'campaign-42');
    expect(
      (transport.requests.single as ClaimCouponRequest).campaignId,
      'campaign-42',
    );
  });
}
