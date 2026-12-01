import 'package:flutter_test/flutter_test.dart';
import 'package:hawkr_seller/features/coupon/presentation/coupon_form_validation.dart';

void main() {
  test('percent campaign without max amount cannot be submitted', () {
    expect(
      hasValidCouponMaxDiscount(isPercent: true, maxDiscountAmount: ''),
      isFalse,
    );
  });

  test('percent campaign requires a positive integer max amount', () {
    expect(
      hasValidCouponMaxDiscount(isPercent: true, maxDiscountAmount: '0'),
      isFalse,
    );
    expect(
      hasValidCouponMaxDiscount(isPercent: true, maxDiscountAmount: '1'),
      isTrue,
    );
    expect(
      hasValidCouponMaxDiscount(isPercent: false, maxDiscountAmount: ''),
      isTrue,
    );
    expect(
      couponMaxDiscountValidation('abc'),
      CouponMaxDiscountValidation.wholeNumber,
    );
  });
}
