import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hawkr_api/gen/hawkr/seller/v1alpha1/seller.connect.client.dart';
import 'package:hawkr_api/gen/hawkr/seller/v1alpha1/seller.connect.spec.dart';
import 'package:hawkr_api/gen/hawkr/seller/v1alpha1/seller.pb.dart';
import 'package:hawkr_api/gen/hawkr/common/v1alpha1/error_reason.pbenum.dart';
import 'package:hawkr_api/testing.dart';
import 'package:hawkr_api/transport.dart' show Code, ConnectException;
import 'package:hawkr_seller/l10n/gen/app_localizations.dart';
import 'package:hawkr_seller/core/l10n/ui_locale.dart';
import 'package:hawkr_seller/core/networking/connect_provider.dart';
import 'package:hawkr_seller/features/seller/data/onboarding_summary.dart'
    show OnboardingSummaryReader, onboardingSummaryReaderProvider;
import 'package:hawkr_seller/features/settings/presentation/shipping_fee_settings_screen.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';

import '../../support/connect_errors.dart';

ShippingFeeSettings _settings({
  required int flatFee,
  int? freeShippingThreshold,
  required int handlingDays,
  String? etag,
}) {
  final settings = ShippingFeeSettings(handlingDays: handlingDays, etag: etag);
  settings.flatFee += flatFee;
  if (freeShippingThreshold != null) {
    settings.freeShippingThreshold += freeShippingThreshold;
  }
  return settings;
}

Future<void> _pump(
  WidgetTester tester,
  SellerAppServiceClient client, {
  void Function()? onSummaryRefresh,
}) async {
  tester.view.physicalSize = const Size(800, 1200);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        sellerClientProvider.overrideWithValue(client),
        if (onSummaryRefresh != null)
          onboardingSummaryReaderProvider.overrideWith(
            () => _RecordingOnboardingSummaryReader(onSummaryRefresh),
          ),
        defaultErrorTextProvider.overrideWithValue((_) => '一般錯誤'),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale.fromSubtags(
          languageCode: 'zh',
          scriptCode: 'Hant',
          countryCode: 'TW',
        ),
        home: const ShippingFeeSettingsScreen(),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('not_found starts empty with handling days set to three', (
    tester,
  ) async {
    final client = SellerAppServiceClient(
      FakeTransportBuilder().unary(SellerAppService.getMyShippingFee, (_, _) {
        throw reasonError(
          Code.notFound,
          ErrorReason.SHIPPING_FEE_NOT_CONFIGURED.name,
        );
      }).build(),
    );
    await _pump(tester, client);

    expect(find.byKey(const ValueKey('shipping-flat-fee')), findsOneWidget);
    expect(find.byKey(const ValueKey('shipping-threshold')), findsOneWidget);
    expect(find.text('3 天'), findsOneWidget);
    expect(find.text('運費設定'), findsWidgets);
  });

  testWidgets('not_found with another reason shows the normal load error', (
    tester,
  ) async {
    final client = SellerAppServiceClient(
      FakeTransportBuilder().unary(SellerAppService.getMyShippingFee, (_, _) {
        throw ConnectException(Code.notFound, 'store unavailable');
      }).build(),
    );
    await _pump(tester, client);

    expect(find.text('無法載入運費設定'), findsOneWidget);
    expect(find.byKey(const ValueKey('shipping-flat-fee')), findsNothing);
  });

  testWidgets(
    'keeps typed values and compares latest values after a conflict',
    (tester) async {
      var getCalls = 0;
      var saveCalls = 0;
      SaveMyShippingFeeRequest? savedRequest;
      final client = SellerAppServiceClient(
        FakeTransportBuilder()
            .unary(SellerAppService.getMyShippingFee, (_, _) {
              getCalls++;
              final settings = getCalls == 1
                  ? _settings(
                      flatFee: 50,
                      freeShippingThreshold: 1000,
                      handlingDays: 2,
                      etag: 'etag-old',
                    )
                  : _settings(
                      flatFee: 80,
                      freeShippingThreshold: 1500,
                      handlingDays: 4,
                      etag: 'etag-latest',
                    );
              return GetMyShippingFeeResponse(settings: settings);
            })
            .unary(SellerAppService.saveMyShippingFee, (request, _) {
              saveCalls++;
              savedRequest = request;
              if (saveCalls == 1) {
                throw reasonError(
                  Code.aborted,
                  ErrorReason.VERSION_CONFLICT.name,
                );
              }
              return SaveMyShippingFeeResponse(settings: request.settings);
            })
            .build(),
      );
      await _pump(tester, client);

      await tester.enterText(
        find.byKey(const ValueKey('shipping-flat-fee')),
        '70',
      );
      await tester.ensureVisible(find.widgetWithText(FilledButton, '儲存'));
      await tester.tap(find.widgetWithText(FilledButton, '儲存'));
      await tester.pumpAndSettle();

      expect(find.text('運費設定已被其他裝置更新，請對照最新內容後再儲存。'), findsOneWidget);
      expect(find.text('目前最新：NT\$80／滿 NT\$1,500 免運／4 天'), findsOneWidget);
      expect(
        tester
            .widget<TextFormField>(
              find.byKey(const ValueKey('shipping-flat-fee')),
            )
            .controller!
            .text,
        '70',
      );
      expect(
        tester
            .widget<TextFormField>(
              find.byKey(const ValueKey('shipping-threshold')),
            )
            .controller!
            .text,
        '1000',
      );
      expect(find.text('2 天'), findsOneWidget);

      await tester.tap(find.widgetWithText(FilledButton, '儲存'));
      await tester.pumpAndSettle();
      expect(saveCalls, 2);
      expect(savedRequest?.settings.flatFee.toInt(), 70);
      expect(savedRequest?.settings.freeShippingThreshold.toInt(), 1000);
      expect(savedRequest?.settings.handlingDays, 2);
      expect(savedRequest?.settings.etag, 'etag-latest');
    },
  );

  testWidgets('conflict comparison read failure shows the general load error', (
    tester,
  ) async {
    var getCalls = 0;
    final client = SellerAppServiceClient(
      FakeTransportBuilder()
          .unary(SellerAppService.getMyShippingFee, (_, _) {
            getCalls++;
            if (getCalls > 1) {
              throw ConnectException(Code.internal, 'reload failed');
            }
            return GetMyShippingFeeResponse(
              settings: _settings(flatFee: 50, handlingDays: 2, etag: 'etag-1'),
            );
          })
          .unary(SellerAppService.saveMyShippingFee, (_, _) {
            throw reasonError(Code.aborted, ErrorReason.VERSION_CONFLICT.name);
          })
          .build(),
    );
    await _pump(tester, client);

    await tester.enterText(
      find.byKey(const ValueKey('shipping-flat-fee')),
      '70',
    );
    await tester.tap(find.widgetWithText(FilledButton, '儲存'));
    await tester.pumpAndSettle();

    expect(find.text('無法載入運費設定'), findsOneWidget);
    expect(find.text('運費設定已被其他裝置更新，請對照最新內容後再儲存。'), findsNothing);
    expect(
      tester
          .widget<TextFormField>(
            find.byKey(const ValueKey('shipping-flat-fee')),
          )
          .controller!
          .text,
      '70',
    );
  });

  testWidgets('leaving while save is pending does not update disposed state', (
    tester,
  ) async {
    final saveResult = Completer<SaveMyShippingFeeResponse>();
    final client = SellerAppServiceClient(
      FakeTransportBuilder()
          .unary(SellerAppService.getMyShippingFee, (_, _) {
            return GetMyShippingFeeResponse(
              settings: _settings(flatFee: 50, handlingDays: 2, etag: 'etag-1'),
            );
          })
          .unary(
            SellerAppService.saveMyShippingFee,
            (_, _) => saveResult.future,
          )
          .build(),
    );
    await _pump(tester, client);

    await tester.tap(find.widgetWithText(FilledButton, '儲存'));
    await tester.pump();
    await tester.pumpWidget(const SizedBox.shrink());
    saveResult.complete(
      SaveMyShippingFeeResponse(
        settings: _settings(flatFee: 50, handlingDays: 2, etag: 'etag-2'),
      ),
    );
    await tester.pumpAndSettle();

    expect(tester.takeException(), isNull);
  });

  testWidgets('save refreshes onboarding and keeps the form if reload fails', (
    tester,
  ) async {
    var getCalls = 0;
    var summaryRefreshes = 0;
    final client = SellerAppServiceClient(
      FakeTransportBuilder()
          .unary(SellerAppService.getMyShippingFee, (_, _) {
            getCalls++;
            if (getCalls > 1) {
              throw ConnectException(Code.internal, 'reload failed');
            }
            return GetMyShippingFeeResponse(
              settings: _settings(flatFee: 60, handlingDays: 3, etag: 'etag-1'),
            );
          })
          .unary(SellerAppService.saveMyShippingFee, (request, _) {
            return SaveMyShippingFeeResponse(
              settings: ShippingFeeSettings(
                flatFee: request.settings.flatFee,
                handlingDays: request.settings.handlingDays,
                etag: 'etag-2',
              ),
            );
          })
          .build(),
    );
    await _pump(tester, client, onSummaryRefresh: () => summaryRefreshes++);

    await tester.ensureVisible(find.widgetWithText(FilledButton, '儲存'));
    await tester.tap(find.widgetWithText(FilledButton, '儲存'));
    await tester.pumpAndSettle();

    expect(summaryRefreshes, 1);
    expect(find.byKey(const ValueKey('shipping-flat-fee')), findsOneWidget);
    expect(find.text('無法載入運費設定'), findsNothing);
    expect(
      tester
          .widget<TextFormField>(
            find.byKey(const ValueKey('shipping-flat-fee')),
          )
          .controller!
          .text,
      '60',
    );
  });

  testWidgets('save sends handling_days and displays server field text', (
    tester,
  ) async {
    SaveMyShippingFeeRequest? savedRequest;
    final client = SellerAppServiceClient(
      FakeTransportBuilder()
          .unary(SellerAppService.getMyShippingFee, (_, _) {
            throw reasonError(
              Code.notFound,
              ErrorReason.SHIPPING_FEE_NOT_CONFIGURED.name,
            );
          })
          .unary(SellerAppService.saveMyShippingFee, (request, _) {
            savedRequest = request;
            throw fieldError('settings.flat_fee', '伺服器欄位錯誤');
          })
          .build(),
    );
    await _pump(tester, client);

    await tester.enterText(
      find.byKey(const ValueKey('shipping-flat-fee')),
      '60',
    );
    await tester.tap(find.byKey(const ValueKey('shipping-handling-days')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('5 天').last);
    await tester.pumpAndSettle();
    expect(
      tester
          .widget<FilledButton>(find.widgetWithText(FilledButton, '儲存'))
          .onPressed,
      isNotNull,
    );
    final saveButton = find.widgetWithText(FilledButton, '儲存');
    await tester.ensureVisible(saveButton);
    await tester.tap(saveButton);
    await tester.pumpAndSettle();

    expect(savedRequest?.settings.handlingDays, 5);
    expect(find.text('伺服器欄位錯誤'), findsOneWidget);
    expect(find.text('一般錯誤'), findsNothing);
  });
}

class _RecordingOnboardingSummaryReader extends OnboardingSummaryReader {
  _RecordingOnboardingSummaryReader(this._onRefresh);

  final void Function() _onRefresh;

  @override
  Future<bool> refresh() async {
    _onRefresh();
    return true;
  }
}
