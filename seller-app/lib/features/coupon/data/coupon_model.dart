// ignore_for_file: invalid_annotation_target

import 'package:freezed_annotation/freezed_annotation.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart' as pb;

part 'coupon_model.freezed.dart';

const couponPerBuyerLimit = 1;

@freezed
abstract class Coupon with _$Coupon {
  const factory Coupon({
    required String templateId,
    @Default('') String title,
    @Default(pb.DiscountType.DISCOUNT_TYPE_CASH) pb.DiscountType type,
    @Default('') String status,
    String? discountAmount,
    String? discountPercent,
    String? thresholdAmount,
    String? maxDiscountAmount,
    String? startAt,
    String? endAt,
    String? issuedCount,
    String? totalIssueLimit,
    String? createdAt,
  }) = _Coupon;
}

class CouponCampaignDetail {
  const CouponCampaignDetail({
    required this.campaign,
    this.reservedCount = 0,
    this.usedCount = 0,
  });

  final Coupon campaign;
  final int reservedCount;
  final int usedCount;
}

/// 優惠券列表頁面狀態
@freezed
abstract class CouponListState with _$CouponListState {
  const factory CouponListState({
    @Default([]) List<Coupon> coupons,
    @Default(false) bool isLoading,
    String? error,
  }) = _CouponListState;
}
