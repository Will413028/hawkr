import 'package:dio/dio.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';

import '../../../config/flavor.dart';
import '../../../core/networking/api_request_helper.dart';
import '../../../core/networking/dio_provider.dart';
import '../../seller/data/current_store.dart';
import '../../../shared/utils/hk_log.dart';
import 'order_model.dart';

part 'order_repository.g.dart';

class OrderRepository with ApiRequestHelper {
  OrderRepository(this._dio, this._ref);
  final Dio _dio;
  final Ref _ref;

  @override
  Dio get dio => _dio;

  Future<List<OrderSummary>> fetchMatchedOrders({
    int page = 1,
    int pageSize = 10,
    String? status,
    String? buyerId,
  }) async {
    HKLog.logD(
      '[OrderRepository] fetchMatchedOrders page=$page pageSize=$pageSize status=$status',
    );
    final resp = await apiGet(
      '/api/v1/app/orders',
      queryParams: {
        'view': 'seller',
        'page': '$page',
        'page_size': '$pageSize',
        'status': ?status,
        'buyer_id': ?buyerId,
      },
    );
    HKLog.logD(
      '[OrderRepository] fetchMatchedOrders resp code=${resp['code']} message=${resp['message']} dataType=${resp['data']?.runtimeType}',
    );
    return _parseOrderList(resp);
  }

  Future<List<OrderSummary>> fetchMatchedWithItemOrders({
    int page = 1,
    int pageSize = 10,
    String? status,
  }) async {
    final resp = await apiGet(
      '/api/v1/app/orders',
      queryParams: {
        'view': 'seller',
        'page': '$page',
        'page_size': '$pageSize',
        'status': ?status,
      },
    );
    return _parseOrderList(resp);
  }

  Future<List<OrderSummary>> fetchOpeningOrders({
    int page = 1,
    int pageSize = 10,
  }) async {
    final resp = await apiGet(
      '/api/v1/app/orders',
      queryParams: {
        'view': 'seller',
        'page': '$page',
        'page_size': '$pageSize',
        'status': '10,20',
      },
    );
    return _parseOrderList(resp);
  }

  Future<OrderSummary> fetchMatchedOrderDetails({
    required String orderSn,
  }) async {
    final resp = await apiGet(
      '/api/v1/app/orders/$orderSn',
      queryParams: {'view': 'seller'},
    );
    final data = resp['data'];
    if (data is Map<String, dynamic>) return OrderSummary.fromJson(data);
    return OrderSummary.fromJson(resp);
  }

  /// 取得訂單原始 JSON（用於抓 paymentMethod, shippingNote 等未建模欄位）
  Future<Map<String, dynamic>> fetchRawOrderJson(String orderSn) async {
    final resp = await apiGet(
      '/api/v1/app/orders/$orderSn',
      queryParams: {'view': 'seller'},
    );
    final data = resp['data'];
    return data is Map<String, dynamic> ? data : resp;
  }

  @Deprecated(
    'Legacy endpoint /order/order/reservation/status does not exist in gateway',
  )
  Future<String?> fetchReservationStatus(String orderSn) async {
    final url = '${F.appFlavor.appApi}/order/order/reservation/status/$orderSn';
    HKLog.logD('[OrderRepository] fetchReservationStatus $url');
    try {
      final res = await _dio.get(
        url,
        options: Options(validateStatus: (s) => true, headers: _jsonHeaders),
      );
      if ((res.statusCode ?? 0) != 200) return null;
      final decoded = res.data;
      if (decoded is Map<String, dynamic>) {
        final s =
            decoded['reservationStatus'] ??
            decoded['status'] ??
            decoded['statusName'] ??
            decoded['statusDesc'] ??
            decoded['state'];
        if (s != null) return s.toString();
        final c = decoded['code'] ?? decoded['statusCode'];
        if (c != null) return c.toString();
      }
      if (decoded is String) return decoded;
    } catch (_) {}
    return null;
  }

  @Deprecated(
    'Legacy endpoint /order/order/reservation/status does not exist in gateway',
  )
  Future<void> setReservationStatus({
    required String orderSn,
    required String status,
  }) async {
    final url = '${F.appFlavor.appApi}/order/order/reservation/status/$orderSn';
    final res = await _dio.post(
      url,
      queryParameters: {'status': status},
      options: Options(validateStatus: (s) => true, headers: _jsonHeaders),
    );
    if ((res.statusCode ?? 0) != 200) throw Exception('HTTP ${res.statusCode}');
    final body = res.data is Map<String, dynamic>
        ? res.data as Map<String, dynamic>
        : null;
    if (body == null) throw Exception('無效的伺服器回應');
    final code = int.tryParse(body['code']?.toString() ?? '') ?? -1;
    if (code != 0) {
      final msg = body['message']?.toString();
      throw Exception((msg == null || msg.isEmpty) ? '更新訂單狀態失敗' : msg);
    }
  }

  @Deprecated(
    'Legacy endpoint /order/order/merchant/claim does not exist in gateway',
  )
  Future<Map<String, dynamic>> claimOrder({
    required String orderSn,
    String? sellerId,
    String? sellerName,
  }) async {
    final mid = sellerId ?? _ref.read(sellerStoreIdProvider);
    if (mid == null) throw Exception('Missing sellerId');
    final mname =
        (sellerName ?? _ref.read(myStoreSnapshotProvider)?.storeName ?? '')
            .trim();
    final uri = Uri.parse('${F.appFlavor.appApi}/order/order/merchant/claim')
        .replace(
          queryParameters: {
            'orderSn': orderSn,
            'merchantId': mid,
            if (mname.isNotEmpty) 'sellerName': mname,
          },
        );
    final res = await _dio.post(
      uri.toString(),
      options: Options(validateStatus: (s) => true, headers: _jsonHeaders),
    );
    HKLog.logD('[OrderRepository] claimOrder $uri -> ${res.statusCode}');
    if ((res.statusCode ?? 0) < 200 || (res.statusCode ?? 0) >= 300) {
      throw Exception('HTTP ${res.statusCode}');
    }
    final body = res.data is Map<String, dynamic>
        ? res.data as Map<String, dynamic>
        : null;
    if (body == null) return {'code': -1, 'message': 'Invalid response'};
    final code = int.tryParse(body['code']?.toString() ?? '') ?? -1;
    final msg = body['message']?.toString();
    if (code == 0) return body;
    if (code == 409) throw Exception('409 already claimed');
    if (code == 404) throw Exception('404 not found');
    if (code == 400) throw Exception('400 bad request');
    throw Exception('Server code $code: ${msg ?? 'Unknown error'}');
  }

  static List<OrderSummary> _parseOrderList(Map<String, dynamic> resp) {
    final data = resp['data'];
    List<dynamic>? list;
    if (data is Map<String, dynamic>) {
      list =
          data['records'] as List<dynamic>? ??
          data['list'] as List<dynamic>? ??
          data['rows'] as List<dynamic>?;
    }
    if (list == null && data is List<dynamic>) list = data;
    list ??=
        resp['records'] as List<dynamic>? ??
        resp['list'] as List<dynamic>? ??
        resp['rows'] as List<dynamic>?;
    if (list == null) return const [];
    return list
        .whereType<Map>()
        .map((e) => OrderSummary.fromJson(e.cast<String, dynamic>()))
        .toList(growable: false);
  }

  static const Map<String, dynamic> _jsonHeaders = {
    'Accept': 'application/json',
    'Content-Type': 'application/json',
  };
}

@riverpod
OrderRepository orderRepository(Ref ref) {
  return OrderRepository(ref.watch(dioProvider), ref);
}

/// 依 orderNo 抓 OrderSummary（keepAlive 快取,用於售後卡片內嵌訂單資訊）
@Riverpod(keepAlive: true)
Future<OrderSummary?> orderByNo(Ref ref, String orderNo) async {
  if (orderNo.isEmpty) return null;
  try {
    return await ref
        .read(orderRepositoryProvider)
        .fetchMatchedOrderDetails(orderSn: orderNo);
  } catch (_) {
    return null;
  }
}
