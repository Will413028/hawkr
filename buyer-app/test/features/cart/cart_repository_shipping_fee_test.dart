import 'dart:convert';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hawkr_buyer/core/codemeta/code_meta.dart';
import 'package:hawkr_buyer/features/address/data/address_model.dart';
import 'package:hawkr_buyer/features/cart/data/cart_model.dart';
import 'package:hawkr_buyer/features/cart/data/cart_repository.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.connect.client.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';
import 'package:hawkr_buyer/features/wallet/data/coupon_repository.dart';

import '../../support/recording_coupon_transport.dart';

class _RecordingAdapter implements HttpClientAdapter {
  final List<Map<String, dynamic>> bodies = [];

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    bodies.add(Map<String, dynamic>.from(options.data as Map));
    return ResponseBody.fromString(
      jsonEncode({
        'code': 0,
        'data': {'shippingFee': '120'},
      }),
      200,
      headers: {
        Headers.contentTypeHeader: [Headers.jsonContentType],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}

void main() {
  test(
    'available coupons send AVAILABLE status and checkout store and amount',
    () async {
      final transport = RecordingCouponTransport(
        responses: [
          ListMyVouchersResponse(
            vouchers: [
              Voucher(
                id: 'voucher-1',
                campaign: Campaign(id: 'campaign-1'),
                estimatedDiscount: Int64(25),
              ),
            ],
          ),
        ],
      );
      final dio = Dio(BaseOptions(baseUrl: 'https://cart.test'));
      addTearDown(dio.close);

      final vouchers = await CartRepository(
        dio,
        coupons: CouponRepository(CouponAppServiceClient(transport.build())),
      ).getAvailableCoupons(storeId: 'store-7', orderAmount: 800);

      final request = transport.requests.single as ListMyVouchersRequest;
      expect(request.statuses, [VoucherStatus.VOUCHER_STATUS_AVAILABLE]);
      expect(request.checkout.storeId, 'store-7');
      expect(request.checkout.orderAmount, Int64(800));
      expect(vouchers.single.estimatedDiscount, Int64(25));
    },
  );

  test('shipping_fee sends the selected option deliveryTemp as is', () async {
    final adapter = _RecordingAdapter();
    final dio = Dio(BaseOptions(baseUrl: 'https://cart.test'))
      ..httpClientAdapter = adapter;
    addTearDown(dio.close);

    final fee = await CartRepository(dio).getShippingFee(
      items: [CartItem(id: 1, skuId: 101, count: 1, price: 100)],
      productIdsBySku: const {101: '9001'},
      shippingOption: {
        'shippingMethod': ShippingMethod.taqbin.value,
        'deliveryTemp': ShippingTemperature.frozen.value,
      },
      address: const Address(
        id: 1,
        townCode: '63000050',
        etag: 'v1',
        receiverName: '測試收件人',
        receiverPhone: '0912345678',
      ),
    );

    expect(fee, 120);
    expect(
      adapter.bodies.single['deliveryTemp'],
      ShippingTemperature.frozen.value,
    );
  });
}
