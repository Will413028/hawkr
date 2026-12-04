import 'package:fixnum/fixnum.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.connect.client.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';
import 'package:hawkr_api/gen/hawkr/common/v1alpha1/store_card.pb.dart';
import 'package:hawkr_buyer/core/session/session_model.dart';
import 'package:hawkr_buyer/core/session/session_provider.dart';
import 'package:hawkr_buyer/core/l10n/ui_locale.dart';
import 'package:hawkr_buyer/features/wallet/data/coupon_repository.dart';
import 'package:hawkr_buyer/features/wallet/data/wallet_repository.dart';
import 'package:hawkr_buyer/features/wallet/presentation/wallet_controller.dart';
import 'package:hawkr_buyer/features/wallet/presentation/wallet_screen.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';
import 'package:hawkr_ui_text/hawkr_ui_text.dart';

import '../../support/recording_coupon_transport.dart';

void main() {
  test('wallet coupon list follows ListMyVouchers page tokens', () async {
    final transport = RecordingCouponTransport(
      responses: [
        ListMyVouchersResponse(
          vouchers: [Voucher(id: 'voucher-1')],
          nextPageToken: 'next-page',
        ),
        ListMyVouchersResponse(vouchers: [Voucher(id: 'voucher-2')]),
      ],
    );
    final repository = CouponRepository(
      CouponAppServiceClient(transport.build()),
    );

    final vouchers = await repository.listMyVouchers(
      statuses: const [VoucherStatus.VOUCHER_STATUS_AVAILABLE],
    );

    expect(vouchers.map((voucher) => voucher.id), ['voucher-1', 'voucher-2']);
    expect(
      transport.requests.map(
        (request) => (request as ListMyVouchersRequest).pageToken,
      ),
      ['', 'next-page'],
    );
  });

  test(
    'wallet tabs request voucher statuses and split expired AVAILABLE vouchers',
    () async {
      final available = Voucher(
        id: 'voucher-available',
        campaign: Campaign(id: 'campaign-available'),
        status: VoucherStatus.VOUCHER_STATUS_AVAILABLE,
      );
      final expired = Voucher(
        id: 'voucher-expired',
        campaign: Campaign(id: 'campaign-expired'),
        status: VoucherStatus.VOUCHER_STATUS_AVAILABLE,
        expired: true,
      );
      final redeemed = Voucher(
        id: 'voucher-redeemed',
        campaign: Campaign(id: 'campaign-redeemed'),
        status: VoucherStatus.VOUCHER_STATUS_REDEEMED,
      );
      final transport = RecordingCouponTransport(
        responses: [
          ListMyVouchersResponse(vouchers: [available, expired]),
          ListMyVouchersResponse(vouchers: [redeemed]),
          ListMyVouchersResponse(vouchers: [expired]),
        ],
      );
      final repository = WalletRepository(
        CouponRepository(CouponAppServiceClient(transport.build())),
      );

      expect(
        (await repository.getMyCoupons(status: 0)).single.id,
        available.id,
      );
      expect((await repository.getMyCoupons(status: 1)).single.id, redeemed.id);
      expect((await repository.getMyCoupons(status: 2)).single.id, expired.id);
      expect(
        transport.requests.map(
          (request) => (request as ListMyVouchersRequest).statuses,
        ),
        [
          [VoucherStatus.VOUCHER_STATUS_AVAILABLE],
          [VoucherStatus.VOUCHER_STATUS_REDEEMED],
          [VoucherStatus.VOUCHER_STATUS_AVAILABLE],
        ],
      );
    },
  );

  test(
    'coupon controller returns immutable display state from the generated voucher',
    () async {
      final voucher = Voucher(
        id: 'voucher-1',
        campaign: Campaign(
          id: 'campaign-1',
          title: '會員券',
          percent: PercentDiscount(percent: 15),
          thresholdAmount: Int64(200),
        ),
      );
      final transport = RecordingCouponTransport(
        responses: [
          ListMyVouchersResponse(vouchers: [voucher]),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          couponRepositoryProvider.overrideWithValue(
            CouponRepository(CouponAppServiceClient(transport.build())),
          ),
          sessionProvider.overrideWith(_ActiveSession.new),
        ],
      );
      addTearDown(container.dispose);
      await container.read(sessionProvider.future);

      final cards = await container.read(
        couponControllerProvider(status: 0).future,
      );

      expect((transport.requests.single as ListMyVouchersRequest).statuses, [
        VoucherStatus.VOUCHER_STATUS_AVAILABLE,
      ]);
      expect(cards.single.id, 'voucher-1');
      expect(cards.single.title, '會員券');
      expect(cards.single.content, contains('8.5折'));
      expect(cards.single.ruleDescription, contains('使用門檻：滿 NT\$200'));
      expect(cards.single.ruleDescription, contains('每人限用：1 次'));
      expect(() => cards.add(cards.single), throwsUnsupportedError);
    },
  );

  test(
    'wallet coupon issuer branches on store presence, not store name',
    () async {
      final transport = RecordingCouponTransport(
        responses: [
          ListMyVouchersResponse(
            vouchers: [
              Voucher(
                id: 'voucher-store',
                campaign: Campaign(
                  storeId: 'store-42',
                  store: StoreCard(id: 'store-42'),
                ),
              ),
              Voucher(
                id: 'voucher-store-no-card',
                campaign: Campaign(
                  id: 'campaign-store-no-card',
                  storeId: 'store-43',
                ),
              ),
              Voucher(
                id: 'voucher-platform',
                campaign: Campaign(id: 'campaign-platform'),
              ),
            ],
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          couponRepositoryProvider.overrideWithValue(
            CouponRepository(CouponAppServiceClient(transport.build())),
          ),
          sessionProvider.overrideWith(_ActiveSession.new),
          uiLocaleProvider.overrideWithValue(UiLocale.zhTW),
        ],
      );
      addTearDown(container.dispose);
      await container.read(sessionProvider.future);

      final cards = await container.read(
        couponControllerProvider(status: 0).future,
      );

      expect(
        walletCouponIssuerLabel(
          isStoreScoped: cards[0].isStoreScoped,
          storeName: cards[0].sellerName,
          locale: UiLocale.zhTW,
        ),
        commonStoreCardClosedStore(UiLocale.zhTW),
      );
      expect(cards[0].isStoreScoped, isTrue);
      expect(cards[0].storeId, 'store-42');
      expect(cards[1].isStoreScoped, isTrue);
      expect(cards[1].storeId, 'store-43');
      expect(cards[1].sellerName, isEmpty);
      expect(
        walletCouponIssuerLabel(
          isStoreScoped: cards[2].isStoreScoped,
          storeName: cards[2].sellerName,
          locale: UiLocale.zhTW,
        ),
        'Hawkr 全站優惠',
      );
      expect(cards[2].isStoreScoped, isFalse);
    },
  );

  test('訪客不發出 ListMyVouchers RPC', () async {
    final transport = RecordingCouponTransport(responses: []);
    final container = ProviderContainer(
      overrides: [
        couponRepositoryProvider.overrideWithValue(
          CouponRepository(CouponAppServiceClient(transport.build())),
        ),
        sessionProvider.overrideWith(_GuestSession.new),
      ],
    );
    addTearDown(container.dispose);
    await container.read(sessionProvider.future);

    final cards = await container.read(
      couponControllerProvider(status: 0).future,
    );

    expect(cards, isEmpty);
    expect(transport.requests, isEmpty);
  });
}

class _ActiveSession extends Session {
  @override
  Future<SessionModel?> build() async =>
      const SessionModel(userId: 'buyer-1', nickname: 'Buyer');
}

class _GuestSession extends Session {
  @override
  Future<SessionModel?> build() async => null;
}
