import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';
import 'package:hawkr_buyer/features/cart/presentation/applied_coupon_refresh.dart';
import 'package:hawkr_buyer/features/cart/presentation/widgets/payment_details_section.dart';

void main() {
  testWidgets('amount change refreshes the applied coupon estimate', (
    tester,
  ) async {
    final requests = <(String, int)>[];
    final refreshing = <bool>[];
    final original = Voucher(
      id: 'voucher-1',
      campaign: Campaign(id: 'campaign-1'),
      estimatedDiscount: Int64(20),
    );
    var applied = original;
    final refresh = AppliedCouponRefresh(
      loadCoupons: ({required storeId, required orderAmount}) async {
        requests.add((storeId, orderAmount));
        return [
          Voucher(
            id: 'voucher-other',
            campaign: Campaign(id: 'campaign-other'),
            estimatedDiscount: Int64(99),
          ),
          Voucher(
            id: 'voucher-1',
            campaign: Campaign(id: 'campaign-1'),
            estimatedDiscount: Int64(65),
          ),
        ];
      },
      onRefreshChanged: refreshing.add,
      onRefreshed:
          ({
            required campaignId,
            required updatedCoupon,
            required storeId,
            required orderAmount,
            required availableCoupons,
          }) {
            applied = updatedCoupon!;
          },
    );
    addTearDown(refresh.dispose);

    refresh.schedule(
      storeId: 'store-1',
      orderAmount: 900,
      campaignId: 'campaign-1',
    );
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pump();

    expect(requests, [('store-1', 900)]);
    expect(applied.estimatedDiscount, Int64(65));
    expect(refreshing, [true, false]);
  });

  testWidgets(
    'applied coupon is removed when it is no longer returned as usable',
    (tester) async {
      final original = Voucher(
        id: 'voucher-1',
        campaign: Campaign(id: 'campaign-1'),
        estimatedDiscount: Int64(20),
      );
      Voucher? applied = original;
      final refresh = AppliedCouponRefresh(
        loadCoupons: ({required storeId, required orderAmount}) async => [
          Voucher(
            id: 'voucher-other',
            campaign: Campaign(id: 'campaign-other'),
            estimatedDiscount: Int64(45),
          ),
        ],
        onRefreshChanged: (_) {},
        onRefreshed:
            ({
              required campaignId,
              required updatedCoupon,
              required storeId,
              required orderAmount,
              required availableCoupons,
            }) {
              applied = updatedCoupon;
            },
      );
      addTearDown(refresh.dispose);

      refresh.schedule(
        storeId: 'store-1',
        orderAmount: 99,
        campaignId: 'campaign-1',
      );
      await tester.pump(const Duration(milliseconds: 350));
      await tester.pump();

      expect(applied, isNull);
    },
  );

  testWidgets('rapid amount changes collapse to one latest checkout query', (
    tester,
  ) async {
    final requests = <int>[];
    final refresh = AppliedCouponRefresh(
      loadCoupons: ({required storeId, required orderAmount}) async {
        requests.add(orderAmount);
        return [
          Voucher(
            id: 'voucher-1',
            campaign: Campaign(id: 'campaign-1'),
            estimatedDiscount: Int64(orderAmount ~/ 10),
          ),
        ];
      },
      onRefreshChanged: (_) {},
      onRefreshed:
          ({
            required campaignId,
            required updatedCoupon,
            required storeId,
            required orderAmount,
            required availableCoupons,
          }) {},
    );
    addTearDown(refresh.dispose);

    for (final amount in [100, 150, 200]) {
      refresh.schedule(
        storeId: 'store-1',
        orderAmount: amount,
        campaignId: 'campaign-1',
      );
      await tester.pump(const Duration(milliseconds: 50));
    }
    await tester.pump(const Duration(milliseconds: 299));
    expect(requests, isEmpty);
    await tester.pump(const Duration(milliseconds: 1));
    await tester.pump();

    expect(requests, [200]);
  });

  testWidgets(
    'failed refresh removes the applied coupon and notifies its owner',
    (tester) async {
      final original = Voucher(
        id: 'voucher-1',
        campaign: Campaign(id: 'campaign-1'),
        estimatedDiscount: Int64(65),
      );
      final applied = {'cart-item-1': original};
      String? failedCampaignId;
      Object? failedError;
      final refresh = AppliedCouponRefresh(
        loadCoupons: ({required storeId, required orderAmount}) async {
          throw StateError('offline');
        },
        onRefreshChanged: (_) {},
        onRefreshed:
            ({
              required campaignId,
              required updatedCoupon,
              required storeId,
              required orderAmount,
              required availableCoupons,
            }) {},
        onRefreshFailed: ({required campaignId, required error}) {
          failedCampaignId = campaignId;
          failedError = error;
          removeAppliedCouponByCampaignId(applied, campaignId);
        },
      );
      addTearDown(refresh.dispose);

      refresh.schedule(
        storeId: 'store-1',
        orderAmount: 900,
        campaignId: 'campaign-1',
      );
      await tester.pump(const Duration(milliseconds: 350));
      await tester.pump();

      expect(failedCampaignId, 'campaign-1');
      expect(failedError, isA<StateError>());
      expect(applied, isEmpty);
    },
  );

  testWidgets('coupon row shows the loading indicator while refreshing', (
    tester,
  ) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: PaymentDetailsSection(
            productTotal: 300,
            shippingTotal: 50,
            couponDiscount: 65,
            couponDiscountLoading: true,
            grandTotal: 285,
            canSelectCoupon: true,
          ),
        ),
      ),
    );

    expect(
      find.byKey(const ValueKey('coupon-discount-loading')),
      findsOneWidget,
    );
    expect(find.text('-NT\$ 65'), findsNothing);
  });
}
