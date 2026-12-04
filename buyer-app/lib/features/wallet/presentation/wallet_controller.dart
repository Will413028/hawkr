import 'package:hawkr_api/taipei_time.dart';
import 'package:hawkr_api/images.dart' show ImagePreset, ImageUri;
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';

import '../../../core/session/session_provider.dart';
import '../data/wallet_repository.dart';

part 'wallet_controller.g.dart';

Duration? _disableCouponAutomaticRetry(int _, Object __) => null;

@Riverpod(keepAlive: true, retry: _disableCouponAutomaticRetry)
class CouponController extends _$CouponController {
  @override
  Future<List<WalletCouponCardState>> build({int status = 0}) async {
    ref.keepAlive();
    final session = ref.watch(sessionProvider).value;
    if (!hasUsableSession(session)) {
      return const [];
    }
    final coupons = await ref
        .watch(walletRepositoryProvider)
        .getMyCoupons(status: status);
    return List.unmodifiable(coupons.map(WalletCouponCardState.fromVoucher));
  }

  Future<void> refresh() async {
    ref.invalidateSelf();
    await future;
  }
}

final class WalletCouponCardState {
  const WalletCouponCardState({
    required this.id,
    required this.title,
    required this.content,
    required this.rule,
    required this.expire,
    required this.expireIsTime,
    required this.discountLabel,
    required this.sellerName,
    required this.isStoreScoped,
    required this.storeId,
    required this.sellerAvatarUrl,
    required this.ruleDescription,
  });

  factory WalletCouponCardState.fromVoucher(Voucher voucher) {
    final campaign = voucher.campaign;
    final threshold = campaign.thresholdAmount.toInt();
    final discount = campaign.hasCash() ? campaign.cash.amount.toInt() : null;
    final percent = campaign.hasPercent() ? campaign.percent.percent : null;
    final maxDiscount = campaign.hasPercent()
        ? campaign.percent.maxAmount.toInt()
        : null;
    final title = campaign.title.trim().isEmpty ? '優惠券' : campaign.title.trim();

    String content;
    String discountLabel;
    if (discount != null && discount > 0) {
      content = threshold > 0
          ? '消費滿 ${_currency(threshold)} 可折抵 ${_currency(discount)}'
          : '現金折抵 ${_currency(discount)}';
      discountLabel = _currency(discount);
    } else if (percent != null && percent > 0) {
      final fold = 10 - percent / 10;
      final foldLabel = _decimal(fold);
      content = threshold > 0
          ? '消費滿 ${_currency(threshold)} 享 $foldLabel折'
          : '$foldLabel折優惠';
      discountLabel = '$foldLabel 折';
    } else {
      content = '優惠券';
      discountLabel = '';
    }

    const usageLimit = 1;
    final ruleParts = <String>[
      if (threshold > 0) '消費滿 ${_currency(threshold)} 可用',
      if (usageLimit > 0) '每人限用 ${usageLimit.toStringAsFixed(0)} 次',
    ];

    final store = campaign.hasStore() ? campaign.store : null;
    final storeId = campaign.storeId.trim();
    final endAt = campaign.hasEndTime() ? campaign.endTime : null;

    return WalletCouponCardState(
      id: voucher.id,
      title: title,
      content: content,
      rule: ruleParts.join('  '),
      expire: _expiryLabel(endAt),
      expireIsTime: endAt != null,
      discountLabel: discountLabel,
      sellerName: store?.name.trim() ?? '',
      isStoreScoped: storeId.isNotEmpty,
      storeId: storeId,
      sellerAvatarUrl: store != null && store.hasLogo()
          ? store.logo.uri(ImagePreset.avatar)
          : '',
      ruleDescription: _ruleDescription(
        threshold: threshold,
        discount: discount,
        percent: percent,
        maxDiscount: maxDiscount,
      ),
    );
  }

  final String id;
  final String title;
  final String content;
  final String rule;
  final String expire;
  final bool expireIsTime;
  final String discountLabel;
  final String sellerName;
  final bool isStoreScoped;
  final String storeId;
  final String sellerAvatarUrl;
  final String ruleDescription;

  static String _currency(num value) {
    final whole = value.toStringAsFixed(0);
    final negative = whole.startsWith('-');
    final digits = negative ? whole.substring(1) : whole;
    final buffer = StringBuffer();
    for (var index = 0; index < digits.length; index++) {
      if (index > 0 && (digits.length - index) % 3 == 0) {
        buffer.write(',');
      }
      buffer.write(digits[index]);
    }
    return '${negative ? '-' : ''}NT\$ $buffer';
  }

  static String _decimal(num value) {
    return value % 1 == 0 ? value.toStringAsFixed(0) : value.toStringAsFixed(1);
  }

  static String _expiryLabel(Timestamp? timestamp) => timestamp == null
      ? ''
      : '有效期至 ${TaipeiDisplay.plain(timestamp.toDateTime(), TaipeiFormat.date)}';

  static String _ruleDescription({
    required int threshold,
    required int? discount,
    required int? percent,
    required int? maxDiscount,
  }) {
    final lines = <String>[];
    if (threshold > 0) {
      lines.add('使用門檻：滿 NT\$${threshold.toStringAsFixed(0)}');
    }
    if (discount != null && discount > 0) {
      final amount = discount;
      lines.add('折抵金額：NT\$${amount.toStringAsFixed(0)}');
    }
    if (percent != null && percent > 0) {
      final fold = 10 - percent / 10;
      lines.add('折扣：${_decimal(fold)} 折');
    }
    if (maxDiscount != null && maxDiscount > 0) {
      final cap = maxDiscount;
      lines.add('折抵上限：NT\$${cap.toStringAsFixed(0)}');
    }
    const usageLimit = 1;
    lines.add('每人限用：${usageLimit.toStringAsFixed(0)} 次');
    return lines.isEmpty ? '無使用規則說明' : lines.join('\n');
  }
}
