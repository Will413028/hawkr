import 'dart:math' as math;

import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';
import 'package:hawkr_api/taipei_time.dart';
import 'package:hawkr_ui_text/hawkr_ui_text.dart';

String couponIdentifier(Voucher coupon) => coupon.campaign.id;

String couponDisplayTitle(Voucher coupon) {
  final title = coupon.campaign.title.trim();
  return title.isEmpty ? '優惠券' : title;
}

String couponDiscountText(Voucher coupon) {
  final campaign = coupon.campaign;
  if (campaign.hasCash() && campaign.cash.amount > 0) {
    return '折抵 NT\$${campaign.cash.amount}';
  }
  if (campaign.hasPercent()) {
    final percent = campaign.percent;
    if (percent.maxAmount > 0) {
      return '最高折抵 NT\$${percent.maxAmount}';
    }
    if (percent.percent > 0) {
      return '${_foldLabel(10 - percent.percent / 10)}折';
    }
  }
  return '優惠內容';
}

String couponExpireText(Voucher coupon) {
  final campaign = coupon.campaign;
  final start = campaign.hasStartTime()
      ? TaipeiDisplay.plain(campaign.startTime.toDateTime(), TaipeiFormat.date)
      : '';
  final end = campaign.hasEndTime()
      ? TaipeiDisplay.plain(campaign.endTime.toDateTime(), TaipeiFormat.date)
      : '';
  if (start.isNotEmpty && end.isNotEmpty) {
    return '使用期限：$start - $end';
  }
  if (end.isNotEmpty) return '有效至 $end';
  if (start.isNotEmpty) return '開始於 $start';
  return '';
}

String couponMerchantText(Voucher coupon, UiLocale locale) {
  final campaign = coupon.campaign;
  if (!campaign.hasStore()) return '';
  final store = campaign.store;
  final name = store.name.trim();
  return '適用商家：${name.isEmpty ? commonStoreCardClosedStore(locale) : name}';
}

String? couponMerchantStoreCode(Voucher coupon) {
  final campaign = coupon.campaign;
  if (!campaign.hasStore()) return null;
  final storeCode = campaign.store.storeCode.trim();
  return storeCode.isEmpty ? null : storeCode;
}

class CouponEffect {
  const CouponEffect({
    required this.deduction,
    required this.label,
    required this.display,
  });

  final double deduction;
  final String label;
  final String display;
}

CouponEffect? resolveCouponEffect(Voucher coupon, double baseAmount) {
  if (baseAmount <= 0) return null;
  final campaign = coupon.campaign;
  final discountText = couponDiscountText(coupon);
  final deduction = campaign.hasCash()
      ? math.min(campaign.cash.amount.toDouble(), baseAmount)
      : campaign.hasPercent()
      ? math.min(
          baseAmount * campaign.percent.percent / 100,
          campaign.percent.maxAmount > 0
              ? campaign.percent.maxAmount.toDouble()
              : baseAmount,
        )
      : 0.0;
  if (deduction <= 0) return null;
  return CouponEffect(
    deduction: deduction,
    label: discountText.isEmpty ? '現金折抵' : '現金折抵（$discountText）',
    display: '-NT\$${deduction.toStringAsFixed(0)}',
  );
}

String _foldLabel(num value) =>
    value % 1 == 0 ? value.toStringAsFixed(0) : value.toStringAsFixed(1);
