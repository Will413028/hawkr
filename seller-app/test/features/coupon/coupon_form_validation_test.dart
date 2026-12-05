import 'package:flutter_test/flutter_test.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart' as pb;
import 'package:hawkr_seller/features/coupon/data/coupon_form_model.dart';

void main() {
  test('percent discount must be between 1 and 99', () {
    expect(
      _form(discountValue: '0').validationErrors,
      contains(CouponFormError.percentOutOfRange),
    );
    expect(
      _form(discountValue: '100').validationErrors,
      contains(CouponFormError.percentOutOfRange),
    );
    expect(_form(discountValue: '1').isValid, isTrue);
    expect(_form(discountValue: '99').isValid, isTrue);
  });

  test('percent campaign requires a positive maximum discount amount', () {
    expect(
      _form(maxDiscountAmount: '').validationErrors,
      contains(CouponFormError.maxDiscountRequired),
    );
    expect(
      _form(maxDiscountAmount: '0').validationErrors,
      contains(CouponFormError.maxDiscountPositive),
    );
    expect(_form(maxDiscountAmount: '1').isValid, isTrue);
    expect(
      _form(
        discountType: pb.DiscountType.DISCOUNT_TYPE_CASH,
        maxDiscountAmount: '',
      ).isValid,
      isTrue,
    );
  });

  test('maps percent amount and Taipei end of day to CampaignInput', () {
    final input = _form(discountValue: '8').toCampaignInput();

    expect(input.percent.percent, 8);
    expect(input.percent.maxAmount, _int64(500));
    expect(input.endTime.toDateTime(), DateTime.utc(2026, 12, 31, 15, 59, 59));
  });
}

CouponFormModel _form({
  pb.DiscountType discountType = pb.DiscountType.DISCOUNT_TYPE_PERCENT,
  String discountValue = '8',
  String maxDiscountAmount = '500',
}) => CouponFormModel(
  title: 'campaign',
  discountType: discountType,
  discountValue: discountValue,
  thresholdAmount: '1000',
  maxDiscountAmount: maxDiscountAmount,
  targetType: pb.TargetType.TARGET_TYPE_ALL,
  startTime: DateTime.utc(2026, 12, 1),
  endDate: DateTime(2026, 12, 31),
  hasEndDate: true,
);

dynamic _int64(int value) => pb.CampaignInput().thresholdAmount + value;
