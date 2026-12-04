import 'dart:async';

import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';

typedef AvailableCouponsLoader =
    Future<List<Voucher>> Function({
      required String storeId,
      required int orderAmount,
    });

typedef AppliedCouponRefreshListener =
    void Function({
      required String campaignId,
      required Voucher? updatedCoupon,
      required String storeId,
      required int orderAmount,
      required List<Voucher> availableCoupons,
    });

void removeAppliedCouponByCampaignId(
  Map<String, Voucher> appliedCoupons,
  String campaignId,
) {
  appliedCoupons.removeWhere((_, coupon) => coupon.campaign.id == campaignId);
}

class AppliedCouponRefresh {
  AppliedCouponRefresh({
    required this.loadCoupons,
    required this.onRefreshChanged,
    required this.onRefreshed,
    this.onRefreshFailed,
    this.debounce = const Duration(milliseconds: 350),
  });

  final AvailableCouponsLoader loadCoupons;
  final void Function(bool refreshing) onRefreshChanged;
  final AppliedCouponRefreshListener onRefreshed;
  final void Function({required String campaignId, required Object error})?
  onRefreshFailed;
  final Duration debounce;

  Timer? _timer;
  int _generation = 0;

  void schedule({
    required String storeId,
    required int orderAmount,
    required String campaignId,
  }) {
    _timer?.cancel();
    final generation = ++_generation;
    onRefreshChanged(true);
    _timer = Timer(debounce, () async {
      try {
        final availableCoupons = await loadCoupons(
          storeId: storeId,
          orderAmount: orderAmount,
        );
        if (generation != _generation) return;
        final updatedCoupon = availableCoupons
            .where((coupon) => coupon.campaign.id == campaignId)
            .firstOrNull;
        onRefreshed(
          campaignId: campaignId,
          updatedCoupon: updatedCoupon,
          storeId: storeId,
          orderAmount: orderAmount,
          availableCoupons: availableCoupons,
        );
      } on Object catch (error) {
        if (generation == _generation) {
          onRefreshFailed?.call(campaignId: campaignId, error: error);
        }
        return;
      } finally {
        if (generation == _generation) onRefreshChanged(false);
      }
    });
  }

  void cancel() {
    _timer?.cancel();
    _timer = null;
    _generation++;
    onRefreshChanged(false);
  }

  void dispose() {
    _timer?.cancel();
    _timer = null;
    _generation++;
  }
}
