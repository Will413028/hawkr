import 'package:flutter/widgets.dart';
import 'package:hawkr_seller/l10n/l10n.dart';

enum CouponMaxDiscountValidation { required, wholeNumber, positive }

CouponMaxDiscountValidation? couponMaxDiscountValidation(String raw) {
  final value = raw.trim();
  if (value.isEmpty) return CouponMaxDiscountValidation.required;
  final amount = int.tryParse(value);
  if (amount == null) return CouponMaxDiscountValidation.wholeNumber;
  if (amount < 1) return CouponMaxDiscountValidation.positive;
  return null;
}

bool hasValidCouponMaxDiscount({
  required bool isPercent,
  required String maxDiscountAmount,
}) => !isPercent || couponMaxDiscountValidation(maxDiscountAmount) == null;

String? couponMaxDiscountErrorText(BuildContext context, String raw) =>
    switch (couponMaxDiscountValidation(raw)) {
      CouponMaxDiscountValidation.required =>
        context.l10n.couponMaxDiscountRequired,
      CouponMaxDiscountValidation.wholeNumber =>
        context.l10n.couponMaxDiscountWholeNumber,
      CouponMaxDiscountValidation.positive =>
        context.l10n.couponMaxDiscountPositive,
      null => null,
    };
