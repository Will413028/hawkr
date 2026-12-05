import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart' as coupon;
import 'package:hawkr_ui_text/hawkr_ui_text.dart';
import 'code_meta.dart';

typedef _LabelResolver = String? Function(String normalized);

class CodeMetaDisplay {
  const CodeMetaDisplay._();

  static String orderStatus(String? raw, {String fallback = '處理中'}) {
    return _resolveLabel(
      raw,
      resolvers: [
        (value) => OrderStatus.fromValue(value)?.label,
        (value) => OrderStatus.fromCode(value.toUpperCase())?.label,
      ],
      fallback: fallback,
    );
  }

  static String paymentMethod(String? raw, {String fallback = ''}) {
    return _resolveLabel(
      raw,
      resolvers: [
        (value) => PaymentMethod.fromValue(value)?.label,
        (value) => PaymentMethod.fromCode(value.toUpperCase())?.label,
      ],
      fallback: fallback,
    );
  }

  static String shippingMethod(String? raw, {String fallback = '未指定'}) {
    return _resolveLabel(
      raw,
      resolvers: [
        (value) => ShippingMethod.fromValue(value)?.label,
        (value) => ShippingMethod.fromCode(value.toUpperCase())?.label,
      ],
      fallback: fallback,
    );
  }

  static String shippingStatus(String? raw, {String fallback = ''}) {
    return _resolveLabel(
      raw,
      resolvers: [
        (value) => ShippingStatus.fromValue(value)?.label,
        (value) => ShippingStatus.fromCode(value.toUpperCase())?.label,
      ],
      fallback: fallback,
    );
  }

  static String couponType(String? raw, {String fallback = ''}) {
    final type = couponTypeMeta(raw);
    if (type != null) {
      return type.uiText(UiLocale.zhTW) ?? _fallback(raw, fallback);
    }
    return _fallback(raw, fallback);
  }

  static coupon.DiscountType? couponTypeMeta(String? raw) {
    final normalized = _normalize(raw);
    if (normalized == null) return null;

    return switch (normalized.toUpperCase()) {
      'CASH' ||
      'DISCOUNT_TYPE_CASH' ||
      '1' => coupon.DiscountType.DISCOUNT_TYPE_CASH,
      'DISCOUNT' ||
      'PERCENT' ||
      'DISCOUNT_TYPE_PERCENT' ||
      '2' => coupon.DiscountType.DISCOUNT_TYPE_PERCENT,
      _ => null,
    };
  }

  static String couponBadgeVariant(String? raw) {
    return switch (couponTypeMeta(raw)) {
      coupon.DiscountType.DISCOUNT_TYPE_PERCENT => 'DISCOUNT',
      coupon.DiscountType.DISCOUNT_TYPE_CASH => 'CASH',
      _ => 'CASH',
    };
  }

  static String refundReason(String? raw, {String fallback = ''}) {
    return _resolveLabel(
      raw,
      resolvers: [
        (value) => RefundReason.fromValue(value)?.label,
        (value) => RefundReason.fromCode(value.toUpperCase())?.label,
      ],
      fallback: fallback,
    );
  }

  static String afterSaleCaseStatus(String? raw, {String fallback = '未知'}) {
    return _resolveLabel(
      raw,
      resolvers: [
        (value) => AfterSaleCaseStatus.fromValue(value)?.label,
        (value) => AfterSaleCaseStatus.fromCode(value.toUpperCase())?.label,
      ],
      fallback: fallback,
    );
  }

  static String afterSaleResolutionType(String? raw, {String fallback = ''}) {
    return _resolveLabel(
      raw,
      resolvers: [
        (value) => AfterSaleResolutionType.fromValue(value)?.label,
        (value) => AfterSaleResolutionType.fromCode(value.toUpperCase())?.label,
      ],
      fallback: fallback,
    );
  }

  static String afterSaleRejectReason(String? raw, {String fallback = ''}) {
    return _resolveLabel(
      raw,
      resolvers: [
        (value) => AfterSaleRejectReason.fromValue(value)?.label,
        (value) => AfterSaleRejectReason.fromCode(value.toUpperCase())?.label,
      ],
      fallback: fallback,
    );
  }

  static String _resolveLabel(
    String? raw, {
    required List<_LabelResolver> resolvers,
    required String fallback,
  }) {
    final normalized = _normalize(raw);
    if (normalized == null) return fallback;

    for (final resolver in resolvers) {
      final label = resolver(normalized);
      if (label != null && label.isNotEmpty) return label;
    }

    return normalized;
  }

  static String? _normalize(String? raw) {
    if (raw == null) return null;
    final value = raw.trim();
    if (value.isEmpty || value == 'null') return null;
    return value;
  }

  static String _fallback(String? raw, String fallback) {
    final normalized = _normalize(raw);
    return normalized ?? fallback;
  }
}
