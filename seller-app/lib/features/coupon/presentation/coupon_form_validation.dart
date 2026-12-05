import 'package:flutter/widgets.dart';
import 'package:hawkr_seller/features/coupon/data/coupon_form_model.dart';
import 'package:hawkr_seller/l10n/l10n.dart';

String? couponFormErrorText(
  BuildContext context,
  CouponFormError? error,
) => switch (error) {
  CouponFormError.percentOutOfRange =>
    context.l10n.couponPercentMustBeOneToNinetyNine,
  CouponFormError.maxDiscountRequired => context.l10n.couponMaxDiscountRequired,
  CouponFormError.maxDiscountInvalid =>
    context.l10n.couponMaxDiscountWholeNumber,
  CouponFormError.maxDiscountPositive => context.l10n.couponMaxDiscountPositive,
  _ => null,
};
