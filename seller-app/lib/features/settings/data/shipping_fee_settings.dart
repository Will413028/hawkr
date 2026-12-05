import 'package:hawkr_api/errors.dart'
    show DefaultErrorText, ErrorAction, ErrorFacts, classifyError;
import 'package:hawkr_api/gen/hawkr/common/v1alpha1/error_reason.pbenum.dart';
import 'package:hawkr_api/gen/hawkr/seller/v1alpha1/seller.pb.dart';
import 'package:hawkr_api/gen/hawkr/seller/v1alpha1/seller.connect.client.dart';
import 'package:hawkr_api/submit.dart';
import 'package:hawkr_api/transport.dart' show Code, ConnectException;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/networking/connect_provider.dart';

abstract interface class ShippingFeeGateway {
  Future<ShippingFeeSettings> getMyShippingFee();

  Future<ShippingFeeSettings> saveMyShippingFee({
    required int flatFee,
    int? freeShippingThreshold,
    required int handlingDays,
    String? etag,
  });
}

final shippingFeeGatewayProvider = Provider<ShippingFeeGateway>(
  (ref) => _ConnectShippingFeeGateway(ref.watch(sellerClientProvider)),
);

final shippingFeeSettingsProvider =
    FutureProvider.autoDispose<ShippingFeeSettings?>((ref) async {
      try {
        final response = await ref
            .watch(shippingFeeGatewayProvider)
            .getMyShippingFee();
        return response;
      } on ConnectException catch (error) {
        final decision = classifyError(ErrorFacts.fromException(error));
        if (error.code == Code.notFound &&
            decision.action == ErrorAction.reason &&
            decision.reason == ErrorReason.SHIPPING_FEE_NOT_CONFIGURED) {
          return null;
        }
        rethrow;
      }
    });

class _ConnectShippingFeeGateway implements ShippingFeeGateway {
  const _ConnectShippingFeeGateway(this._client);

  final SellerAppServiceClient _client;

  @override
  Future<ShippingFeeSettings> getMyShippingFee() async {
    final response = await _client.getMyShippingFee(GetMyShippingFeeRequest());
    return response.settings;
  }

  @override
  Future<ShippingFeeSettings> saveMyShippingFee({
    required int flatFee,
    int? freeShippingThreshold,
    required int handlingDays,
    String? etag,
  }) async {
    final settings = ShippingFeeSettings(
      handlingDays: handlingDays,
      etag: etag,
    );
    settings.flatFee += flatFee;
    if (freeShippingThreshold != null) {
      settings.freeShippingThreshold += freeShippingThreshold;
    }
    final response = await _client.saveMyShippingFee(
      SaveMyShippingFeeRequest(settings: settings),
    );
    return response.settings;
  }
}

SubmitError shippingFeeSubmitError(
  Object error, {
  required DefaultErrorText defaults,
  required ShippingFeeSettings request,
}) => submitError(
  error,
  defaults: defaults,
  request: SaveMyShippingFeeRequest(settings: request),
);

String? shippingFeeFieldMessage(Map<String, String> fields, String path) =>
    fieldMessage(fields, [path, 'settings.$path']);
