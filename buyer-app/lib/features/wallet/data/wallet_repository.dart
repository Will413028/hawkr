import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';

import 'coupon_repository.dart';

part 'wallet_repository.g.dart';

@riverpod
WalletRepository walletRepository(Ref ref) =>
    WalletRepository(ref.watch(couponRepositoryProvider));

class WalletRepository {
  WalletRepository(this._coupons);

  final CouponRepository _coupons;

  Future<List<Voucher>> getMyCoupons({int status = 0}) async {
    final statuses = switch (status) {
      0 || 2 => [VoucherStatus.VOUCHER_STATUS_AVAILABLE],
      1 => [VoucherStatus.VOUCHER_STATUS_REDEEMED],
      _ => const <VoucherStatus>[],
    };
    final vouchers = await _coupons.listMyVouchers(statuses: statuses);
    return List.unmodifiable(
      vouchers.where(
        (voucher) => switch (status) {
          0 => !voucher.expired,
          2 => voucher.expired,
          _ => true,
        },
      ),
    );
  }

  Future<Voucher> claimCoupon(String campaignId) =>
      _coupons.claimCoupon(campaignId);
}
