import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart' as pb;
import 'package:hawkr_api/taipei_time.dart' show Timestamp;

final _zero = pb.CampaignInput().thresholdAmount;

DateTime couponEndOfTaipeiDay(DateTime pickedDay) =>
    DateTime.utc(pickedDay.year, pickedDay.month, pickedDay.day, 15, 59, 59);

pb.CampaignInput buildCouponCampaignInput({
  required String title,
  required bool isPercent,
  required String discountValue,
  required String thresholdAmount,
  required String maxDiscountAmount,
  required pb.TargetType targetType,
  required DateTime startTime,
  required DateTime endTime,
  List<String> designatedBuyerIds = const [],
}) {
  final threshold = thresholdAmount.trim();
  final maxAmount = maxDiscountAmount.trim();
  if (isPercent && (int.tryParse(maxAmount) ?? 0) < 1) {
    throw ArgumentError.value(maxDiscountAmount, 'maxDiscountAmount');
  }
  return pb.CampaignInput(
    title: title,
    cash: isPercent ? null : pb.CashDiscount(amount: _asInt64(discountValue)),
    percent: isPercent
        ? pb.PercentDiscount(
            percent: int.parse(discountValue),
            maxAmount: _asInt64(maxAmount),
          )
        : null,
    thresholdAmount: _asInt64(threshold.isEmpty ? '0' : threshold),
    targetType: targetType,
    startTime: Timestamp.fromDateTime(startTime.toUtc()),
    endTime: Timestamp.fromDateTime(endTime.toUtc()),
    designatedBuyerIds: designatedBuyerIds,
  );
}

dynamic _asInt64(String value) => _zero + int.parse(value);
