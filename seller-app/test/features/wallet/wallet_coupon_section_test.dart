import 'dart:async';

import 'package:hawkr_api/transport.dart';
import 'package:hawkr_seller/features/coupon/data/coupon_model.dart';
import 'package:hawkr_seller/features/coupon/presentation/coupon_controller.dart';
import 'package:hawkr_seller/features/wallet/presentation/wallet_coupon_section.dart';
import 'package:hawkr_seller/shared/utils/floating_toast.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_screenutil/flutter_screenutil.dart';
import 'package:flutter_test/flutter_test.dart';

import '../../support/connect_errors.dart';

class _CouponFixture extends CouponListController {
  @override
  FutureOr<CouponListState> build() => const CouponListState(
    coupons: [
      Coupon(templateId: 'campaign-1', title: 'campaign', status: 'UNUSED'),
    ],
  );

  @override
  Future<bool> delete(String templateId) async => throw reasonError(
    Code.failedPrecondition,
    'CAMPAIGN_CANNOT_END',
    message: '優惠券無法撤銷',
  );
}

void main() {
  testWidgets('刪除 Connect 失敗時顯示共用錯誤訊息與既有計數', (tester) async {
    addTearDown(FloatingToast.dismiss);
    tester.view
      ..devicePixelRatio = 1
      ..physicalSize = const Size(402, 1600);
    addTearDown(tester.view.reset);

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          couponListControllerProvider.overrideWith(_CouponFixture.new),
        ],
        child: ScreenUtilInit(
          designSize: const Size(414, 896),
          enableScaleWH: () => false,
          enableScaleText: () => false,
          builder: (_, _) => const MaterialApp(
            home: Scaffold(
              body: SingleChildScrollView(child: WalletCouponSection()),
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.bySemanticsLabel('刪除優惠券'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('campaign'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('刪除 (1)'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('確認刪除'));
    await tester.pumpAndSettle();

    expect(find.text('刪除完成：成功 0，失敗 1\n優惠券無法撤銷'), findsOneWidget);
    await tester.pump(const Duration(seconds: 2));
  });
}
