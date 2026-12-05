import 'package:hawkr_seller/core/theme/app_theme.dart';
import 'package:hawkr_seller/features/order/data/after_sale_model.dart';
import 'package:hawkr_seller/features/order/data/order_model.dart';
import 'package:hawkr_seller/features/order/data/seller_after_sale_lookup.dart';
import 'package:hawkr_seller/features/order/presentation/order_card_widgets/order_bottom_row.dart';
import 'package:hawkr_seller/features/order/presentation/order_card_widgets/pill_button.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_screenutil/flutter_screenutil.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hawkr_seller/l10n/gen/app_localizations.dart';

void main() {
  for (final afterSale in const [
    (status: '0', label: '售後申請'),
    (status: '27', label: '確認收貨'),
  ]) {
    testWidgets('compact footer preserves ${afterSale.label}', (tester) async {
      await _pump(
        tester,
        width: 320,
        scale: 1.4,
        afterSale: AfterSaleCase(
          orderNo: _order.orderSn,
          status: afterSale.status,
        ),
        child: _footer(_order),
      );
      expect(find.widgetWithText(PillButton, afterSale.label), findsOneWidget);
      expect(find.text('細節'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
}

Widget _footer(OrderSummary order) =>
    OrderBottomRow(order: order, onSetLoading: (_, _) {}, onReload: () {});

Future<void> _pump(
  WidgetTester tester, {
  required Widget child,
  double width = 402,
  double scale = 1,
  AfterSaleCase? afterSale,
}) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = Size(width, 874);
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        sellerAfterSaleLookupProvider.overrideWith(
          () => _AfterSaleLookup(afterSale),
        ),
      ],
      child: ScreenUtilInit(
        designSize: const Size(414, 896),
        enableScaleWH: () => false,
        enableScaleText: () => false,
        builder: (_, _) => MaterialApp(
          locale: const Locale('zh'),
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          theme: AppTheme.light,
          builder: (context, child) => MediaQuery(
            data: MediaQuery.of(
              context,
            ).copyWith(textScaler: TextScaler.linear(scale)),
            child: child!,
          ),
          home: Scaffold(
            body: SingleChildScrollView(
              padding: const EdgeInsets.all(12),
              child: child,
            ),
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

class _AfterSaleLookup extends SellerAfterSaleLookup {
  _AfterSaleLookup(this.afterSale);
  final AfterSaleCase? afterSale;
  @override
  Future<Map<String, AfterSaleCase>> build() async {
    final value = afterSale;
    return value == null ? {} : {value.orderNo: value};
  }
}

const _order = OrderSummary(
  id: 'O125369895',
  orderSn: 'O125369895',
  statusCode: 20,
  title: '訂單',
  subtitle: '20',
  dateTime: '2026-09-22T06:38:00+08:00',
  productName: '當季水果',
  price: '125',
  totalAmount: 250,
  buyerName: '陳小日',
  recipientName: '陳小日',
  shippingAddress: '桃園市桃園區鎮撫街1號',
  shippingMethod: '3001',
  shipmentStatus: '91',
  shippingStatus: '91',
  items: [OrderItem(name: '當季水果', price: '125', quantity: 2)],
);
