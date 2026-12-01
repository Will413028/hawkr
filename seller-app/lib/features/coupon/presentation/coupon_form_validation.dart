String? couponMaxDiscountError(String raw) {
  final value = raw.trim();
  if (value.isEmpty) return '請填寫最高折抵上限';
  final amount = int.tryParse(value);
  if (amount == null) return '最高折抵上限只能是數字';
  if (amount < 1) return '最高折抵上限至少為 1 元';
  return null;
}

bool hasValidCouponMaxDiscount({
  required bool isPercent,
  required String maxDiscountAmount,
}) => !isPercent || couponMaxDiscountError(maxDiscountAmount) == null;
