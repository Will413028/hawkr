import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart' as pb;
import 'package:hawkr_api/taipei_time.dart' show Timestamp;
import 'package:hawkr_seller/core/codemeta/code_meta.dart';

final _zero = pb.CampaignInput().thresholdAmount;

enum CouponFormError {
  titleRequired,
  discountRequired,
  discountInvalid,
  percentOutOfRange,
  maxDiscountRequired,
  maxDiscountInvalid,
  maxDiscountPositive,
  thresholdInvalid,
  endDateRequired,
  audienceRequired,
}

class CouponFormModel {
  const CouponFormModel({
    required this.title,
    required this.discountType,
    required this.discountValue,
    required this.thresholdAmount,
    required this.maxDiscountAmount,
    required this.targetType,
    required this.startTime,
    required this.endDate,
    required this.hasEndDate,
    this.designatedBuyerIds = const [],
  });

  final String title;
  final CouponType discountType;
  final String discountValue;
  final String thresholdAmount;
  final String maxDiscountAmount;
  final pb.TargetType targetType;
  final DateTime startTime;
  final DateTime endDate;
  final bool hasEndDate;
  final List<String> designatedBuyerIds;

  bool get isPercent => discountType == CouponType.percent;

  CouponFormError? get discountError {
    final value = discountValue.trim();
    if (value.isEmpty) return null;
    final amount = int.tryParse(value);
    if (isPercent) {
      if (amount == null || amount < 1 || amount > 99) {
        return CouponFormError.percentOutOfRange;
      }
    } else if (amount == null) {
      return CouponFormError.discountInvalid;
    }
    return null;
  }

  CouponFormError? get maxDiscountError {
    if (!isPercent) return null;
    final value = maxDiscountAmount.trim();
    if (value.isEmpty) return CouponFormError.maxDiscountRequired;
    final amount = int.tryParse(value);
    if (amount == null) return CouponFormError.maxDiscountInvalid;
    if (amount < 1) return CouponFormError.maxDiscountPositive;
    return null;
  }

  Set<CouponFormError> get validationErrors {
    final errors = <CouponFormError>{};
    if (title.trim().isEmpty) errors.add(CouponFormError.titleRequired);
    if (discountValue.trim().isEmpty) {
      errors.add(CouponFormError.discountRequired);
    } else if (discountError case final error?) {
      errors.add(error);
    }
    if (maxDiscountError case final error?) errors.add(error);
    if (thresholdAmount.trim().isNotEmpty &&
        int.tryParse(thresholdAmount.trim()) == null) {
      errors.add(CouponFormError.thresholdInvalid);
    }
    if (!hasEndDate) errors.add(CouponFormError.endDateRequired);
    if (targetType == pb.TargetType.TARGET_TYPE_DESIGNATED &&
        designatedBuyerIds.isEmpty) {
      errors.add(CouponFormError.audienceRequired);
    }
    return errors;
  }

  bool get isValid => validationErrors.isEmpty;

  pb.CampaignInput toCampaignInput() => pb.CampaignInput(
    title: title.trim(),
    cash: isPercent
        ? null
        : pb.CashDiscount(amount: _asInt64(discountValue.trim())),
    percent: isPercent
        ? pb.PercentDiscount(
            percent: int.parse(discountValue.trim()),
            maxAmount: _asInt64(maxDiscountAmount.trim()),
          )
        : null,
    thresholdAmount: _asInt64(
      thresholdAmount.trim().isEmpty ? '0' : thresholdAmount.trim(),
    ),
    targetType: targetType,
    startTime: Timestamp.fromDateTime(startTime.toUtc()),
    endTime: Timestamp.fromDateTime(couponEndOfTaipeiDay(endDate)),
    designatedBuyerIds: designatedBuyerIds,
  );
}

DateTime couponEndOfTaipeiDay(DateTime pickedDay) =>
    DateTime.utc(pickedDay.year, pickedDay.month, pickedDay.day, 15, 59, 59);

dynamic _asInt64(String value) => _zero + int.parse(value);
