import 'package:fixnum/fixnum.dart';
import 'package:hawkr_api/gen/hawkr/common/v1alpha1/store_card.pb.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';
import 'package:hawkr_buyer/features/cart/presentation/widgets/coupon_helpers.dart';
import 'package:hawkr_ui_text/hawkr_ui_text.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test(
    'store coupon merchant row shows the card name or closed-store text',
    () {
      final namedStore = Voucher(
        campaign: Campaign(
          storeId: 'store-1',
          store: StoreCard(id: 'store-1', name: '果物店'),
        ),
      );
      final unnamedStore = Voucher(
        campaign: Campaign(
          storeId: 'store-2',
          store: StoreCard(id: 'store-2'),
        ),
      );

      expect(couponMerchantText(namedStore, UiLocale.zhTW), '適用商家：果物店');
      expect(
        couponMerchantText(unnamedStore, UiLocale.zhTW),
        '適用商家：${commonStoreCardClosedStore(UiLocale.zhTW)}',
      );
      expect(
        couponMerchantText(unnamedStore, UiLocale.zhTW),
        isNot(contains('store-2')),
      );
    },
  );

  test('platform coupon has no merchant row', () {
    expect(
      couponMerchantText(Voucher(campaign: Campaign()), UiLocale.zhTW),
      isEmpty,
    );
  });

  test('merchant card alone does not make a campaign store-scoped', () {
    expect(
      couponMerchantText(
        Voucher(
          campaign: Campaign(store: StoreCard(id: 'store-3')),
        ),
        UiLocale.zhTW,
      ),
      isEmpty,
    );
  });

  test('missing store card does not invent merchant display data', () {
    final coupon = Voucher(campaign: Campaign(storeId: 'store-4'));

    expect(couponMerchantText(coupon, UiLocale.zhTW), isEmpty);
    expect(couponMerchantStoreCode(coupon), isNull);
  });

  test('percent coupon text includes its rate when a maximum is set', () {
    final coupon = Voucher(
      campaign: Campaign(
        percent: PercentDiscount(percent: 20, maxAmount: Int64(80)),
      ),
    );

    expect(couponDiscountText(coupon), '最高折抵 NT\$80（8折）');
  });

  test('coupon effect uses the checkout estimated discount', () {
    final coupon = Voucher(
      campaign: Campaign(
        percent: PercentDiscount(percent: 20, maxAmount: Int64(100)),
      ),
      estimatedDiscount: Int64(37),
    );

    final effect = resolveCouponEffect(coupon, 300);

    expect(effect?.deduction, 37);
    expect(effect?.display, '-NT\$37');
  });
}
