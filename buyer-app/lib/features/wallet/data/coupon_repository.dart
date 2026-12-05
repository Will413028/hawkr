import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.connect.client.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';

import '../../../core/networking/connect_provider.dart';

part 'coupon_repository.g.dart';

@riverpod
CouponRepository couponRepository(Ref ref) =>
    CouponRepository(ref.watch(couponAppClientProvider));

class CouponRepository {
  CouponRepository(this._client);

  static const pageSize = 100;

  final CouponAppServiceClient _client;

  Future<List<Voucher>> listMyVouchers({
    List<VoucherStatus> statuses = const [],
    Checkout? checkout,
  }) async {
    final vouchers = <Voucher>[];
    var pageToken = '';
    do {
      final response = await _client.listMyVouchers(
        ListMyVouchersRequest(
          pageSize: pageSize,
          pageToken: pageToken,
          statuses: statuses,
          checkout: checkout,
        ),
      );
      vouchers.addAll(response.vouchers);
      pageToken = response.nextPageToken;
    } while (pageToken.isNotEmpty);
    return List.unmodifiable(vouchers);
  }

  Future<Voucher> claimCoupon(String campaignId) async {
    final response = await _client.claimCoupon(
      ClaimCouponRequest(campaignId: campaignId),
    );
    return response.voucher;
  }
}
