import 'dart:collection';

import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.connect.spec.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';
import 'package:hawkr_api/testing.dart';
import 'package:hawkr_api/transport.dart';

final class RecordingCouponTransport {
  RecordingCouponTransport({required Iterable<Object> responses})
    : _responses = Queue.of(responses);

  final Queue<Object> _responses;
  final List<Object> requests = [];

  Transport build() => FakeTransportBuilder()
      .unary(CouponAppService.listMyVouchers, (request, _) {
        requests.add(request);
        return _next<ListMyVouchersResponse>();
      })
      .unary(CouponAppService.claimCoupon, (request, _) {
        requests.add(request);
        return _next<ClaimCouponResponse>();
      })
      .build();

  T _next<T extends Object>() => _responses.removeFirst() as T;
}
