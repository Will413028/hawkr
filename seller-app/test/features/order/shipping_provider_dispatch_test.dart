import 'package:hawkr_seller/core/codemeta/shipping_presentation.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('unsupported shipping methods do not map to another provider', () {
    expect(shippingPresentationOf('3001').isSupported, isTrue);
    expect(shippingPresentationOf('3002').isSupported, isTrue);
    for (final method in const ['3003', '3005', '', '9999']) {
      expect(shippingPresentationOf(method).isSupported, isFalse);
    }
  });
}
