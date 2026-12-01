import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart' as pb;
import 'package:hawkr_seller/features/coupon/data/coupon_model.dart';
import 'package:hawkr_seller/features/coupon/presentation/add_coupon_screen.dart';
import 'package:hawkr_seller/features/coupon/presentation/coupon_controller.dart';
import 'package:hawkr_seller/features/coupon/presentation/coupon_editor_screen.dart';
import 'package:hawkr_seller/l10n/gen/app_localizations.dart';
import 'package:flutter_screenutil/flutter_screenutil.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';

void main() {
  testWidgets(
    'AddCouponScreen filters decimal percent input and ends day in Taipei',
    (tester) async {
      pb.CampaignInput? submitted;
      final fixedNow = DateTime(2026, 12, 1, 12);
      final dateBeforePump = fixedNow.add(const Duration(days: 30));
      final router = await _pump(
        tester,
        clock: () => fixedNow,
        onCreate: (value) => submitted = value,
      );
      unawaited(router.push('/add'));
      await tester.pumpAndSettle();

      final discountField = find.byType(TextField).at(1);
      await tester.enterText(discountField, '8.5');
      expect(tester.widget<TextField>(discountField).controller!.text, '85');
      expect(
        tester.widget<TextField>(discountField).decoration!.suffixText,
        '%',
      );
      await tester.enterText(find.byType(TextField).at(0), '測試優惠');
      await tester.enterText(discountField, '100');
      await tester.pumpAndSettle();
      expect(
        tester.widget<TextField>(discountField).decoration!.errorText,
        '折扣百分比需介於 1% 至 99%',
      );
      expect(
        tester.widget<ElevatedButton>(find.byType(ElevatedButton)).onPressed,
        isNull,
      );
      expect(find.text('折扣百分比需介於 1% 至 99%'), findsOneWidget);
      await tester.enterText(discountField, '8');
      await tester.pumpAndSettle();
      expect(find.text('8% OFF'), findsOneWidget);
      await tester.enterText(find.byType(TextField).at(2), '100');
      await tester.enterText(find.byType(TextField).at(3), '0');

      expect(
        tester.widget<ElevatedButton>(find.byType(ElevatedButton)).onPressed,
        isNotNull,
      );
      await tester.ensureVisible(find.text('發放優惠券'));
      await tester.tap(find.text('發放優惠券'));
      await tester.pump();
      await tester.pump(const Duration(seconds: 3));

      expect(submitted, isNotNull);
      expect(submitted!.percent.percent, 8);
      _expectTaipeiDayEnd(submitted!.endTime.toDateTime(), dateBeforePump);
    },
  );

  testWidgets('CouponEditorScreen validates percent and ends day in Taipei', (
    tester,
  ) async {
    pb.CampaignInput? submitted;
    final fixedNow = DateTime(2026, 12, 1, 12);
    final selectedDay = fixedNow.add(const Duration(days: 7));
    final router = await _pump(
      tester,
      clock: () => fixedNow,
      onCreate: (value) => submitted = value,
    );
    unawaited(router.push('/editor'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    await tester.enterText(find.byType(TextField).at(0), '編輯優惠');
    await tester.drag(find.byType(ListView), const Offset(0, -500));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text('百分比折扣'));
    await tester.tap(find.text('百分比折扣'));
    await tester.pumpAndSettle();
    final discountField = find.byType(TextField).at(1);
    await tester.enterText(discountField, '100');
    await tester.pumpAndSettle();
    expect(find.text('折扣百分比需介於 1% 至 99%'), findsOneWidget);
    await tester.enterText(discountField, '8');
    await tester.enterText(find.byType(TextField).at(3), '100');
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('常用期限'),
      500,
      scrollable: find.byType(Scrollable).first,
    );
    final sevenDays = find.text('7 天');
    await tester.ensureVisible(sevenDays);
    await tester.tap(sevenDays);
    await tester.pumpAndSettle();
    final submit = find.text('儲存並發放優惠券');
    await tester.scrollUntilVisible(
      submit,
      500,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.tap(submit);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    expect(submitted, isNotNull);
    _expectTaipeiDayEnd(submitted!.endTime.toDateTime(), selectedDay);
  });
}

void _expectTaipeiDayEnd(DateTime utcEnd, DateTime pickedDay) {
  expect(utcEnd.isUtc, isTrue);
  expect(utcEnd.year, pickedDay.year);
  expect(utcEnd.month, pickedDay.month);
  expect(utcEnd.day, pickedDay.day);
  expect(utcEnd.hour, 15);
  expect(utcEnd.minute, 59);
  expect(utcEnd.second, 59);
}

Future<GoRouter> _pump(
  WidgetTester tester, {
  required DateTime Function() clock,
  required ValueChanged<pb.CampaignInput> onCreate,
}) async {
  final router = GoRouter(
    routes: [
      GoRoute(
        path: '/',
        builder: (context, _) => Scaffold(
          body: Column(
            children: [
              TextButton(
                onPressed: () => context.push('/add'),
                child: const Text('add'),
              ),
              TextButton(
                onPressed: () => context.push('/editor'),
                child: const Text('editor'),
              ),
            ],
          ),
        ),
      ),
      GoRoute(
        path: '/add',
        builder: (_, _) => AddCouponScreen(
          clock: clock,
          preselectedUser: const PreselectedUser(name: '會員', id: 'buyer-1'),
        ),
      ),
      GoRoute(
        path: '/editor',
        builder: (_, _) => CouponEditorScreen(clock: clock),
      ),
    ],
  );
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        couponListControllerProvider.overrideWith(
          () => _CouponFixture(onCreate),
        ),
      ],
      child: ScreenUtilInit(
        designSize: const Size(414, 896),
        enableScaleWH: () => false,
        enableScaleText: () => false,
        builder: (_, _) => MaterialApp.router(
          locale: const Locale('zh'),
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          routerConfig: router,
        ),
      ),
    ),
  );
  return router;
}

class _CouponFixture extends CouponListController {
  _CouponFixture(this.onCreate);

  final ValueChanged<pb.CampaignInput> onCreate;

  @override
  FutureOr<CouponListState> build() => const CouponListState();

  @override
  Future<Coupon> create(pb.CampaignInput campaign) async {
    onCreate(campaign);
    return const Coupon(templateId: 'created');
  }
}
