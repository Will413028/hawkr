import 'package:dio/dio.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';

import '../../../core/networking/api_request_helper.dart';
import '../../../core/networking/dio_provider.dart';

part 'product_repository.g.dart';

class ProductRepository with ApiRequestHelper {
  ProductRepository(this._dio);
  final Dio _dio;

  @override
  Dio get dio => _dio;

  Future<Map<String, dynamic>> getMyProducts({
    int page = 1,
    int size = 20,
    String? status,
  }) async {
    return apiGet(
      '/api/v1/app/products',
      queryParams: {
        'view': 'manage',
        'page': '$page',
        'page_size': '$size',
        'status': ?status,
      },
    );
  }

  Future<Map<String, dynamic>> createProduct({
    required String idempotencyKey,
    required String name,
    required String categoryId,
    String? origin,
    String? description,
    List<Map<String, dynamic>>? descriptionBlocks,
    List<Map<String, dynamic>>? images,
    List<Map<String, dynamic>>? skus,
    String? status,
  }) async {
    Map<String, dynamic>? descriptionInput;
    if (descriptionBlocks != null && descriptionBlocks.isNotEmpty) {
      descriptionInput = {'version': '1.0', 'blocks': descriptionBlocks};
    } else if (description != null && description.isNotEmpty) {
      descriptionInput = {
        'version': '1.0',
        'blocks': [
          {'type': 'text', 'content': description},
        ],
      };
    }

    return apiPost(
      '/api/v1/app/products',
      body: {
        'idempotencyKey': idempotencyKey,
        'name': name,
        'categoryId': categoryId,
        if (origin != null && origin.isNotEmpty) 'origin': origin,
        'description': ?descriptionInput,
        if (images != null && images.isNotEmpty) 'images': images,
        if (skus != null && skus.isNotEmpty) 'skus': skus,
        'status': ?status,
      },
    );
  }

  Future<Map<String, dynamic>> updateProduct(
    String productId, {
    String? idempotencyKey,
    String? name,
    String? categoryId,
    String? origin,
    String? description,
    List<Map<String, dynamic>>? descriptionBlocks,
    List<Map<String, dynamic>>? images,
    List<Map<String, dynamic>>? skus,
    String? status,
  }) async {
    Map<String, dynamic>? descriptionInput;
    if (descriptionBlocks != null && descriptionBlocks.isNotEmpty) {
      descriptionInput = {'version': '1.0', 'blocks': descriptionBlocks};
    } else if (description != null && description.isNotEmpty) {
      descriptionInput = {
        'version': '1.0',
        'blocks': [
          {'type': 'text', 'content': description},
        ],
      };
    }

    return apiPut(
      '/api/v1/app/products/$productId',
      body: {
        'idempotencyKey': ?idempotencyKey,
        'name': ?name,
        'categoryId': ?categoryId,
        'origin': ?origin,
        'description': ?descriptionInput,
        'images': ?images,
        'skus': ?skus,
        'status': ?status,
      },
    );
  }

  Future<Map<String, dynamic>> deleteProduct(dynamic productId) async {
    return apiDelete('/api/v1/app/products/$productId');
  }

  Future<Map<String, dynamic>> setProductStatus(
    dynamic productId, {
    required String status,
  }) async {
    return apiPut(
      '/api/v1/app/products/$productId/status',
      body: {'status': status},
    );
  }

  Future<Map<String, dynamic>> getProductSkus(dynamic productId) async {
    return apiGet('/api/v1/app/products/$productId/skus');
  }

  Future<Map<String, dynamic>> getProductDetail(dynamic productId) {
    return apiGet('/api/v1/app/products/$productId');
  }

  Future<List<Map<String, dynamic>>> fetchCategories({
    bool forceRefresh = false,
  }) async {
    final result = await apiGet('/api/v1/app/categories/tree');
    final data = result['data'];
    if (data is List) {
      return data.cast<Map<String, dynamic>>();
    }
    return [];
  }

  Future<List<Map<String, dynamic>>> fetchSellerCategoryTree() async {
    final result = await apiGet('/api/v1/app/categories/tree');
    final data = result['data'];
    if (data is List) {
      return data.cast<Map<String, dynamic>>();
    }
    return [];
  }

  Future<Map<String, dynamic>> getCategoryPath(int categoryId) {
    return apiGet('/api/v1/public/categories/$categoryId/path');
  }

  Future<Map<String, dynamic>> getCategoryPathByCatalogId(int catalogId) {
    return apiGet('/api/v1/public/categories/$catalogId/path');
  }

  Future<Map<String, dynamic>> getCategoryPathByCandidateId(int candidateId) {
    return apiGet('/api/v1/public/categories/$candidateId/path');
  }

  Future<Map<String, dynamic>> submitCategoryCandidate({
    required String name,
    required int parentId,
    String? icon,
  }) {
    return apiPost(
      '/api/v1/app/categories',
      body: {'name': name, 'parentId': parentId.toString(), 'icon_url': ?icon},
    );
  }

  Future<List<Map<String, dynamic>>> getSellerProductGrades(
    String sellerId,
    dynamic skuId,
  ) async {
    final result = await apiGet('/api/v1/app/products/$skuId/skus');
    final data = result['data'];
    if (data is List) {
      return data.cast<Map<String, dynamic>>();
    }
    if (data is Map<String, dynamic>) {
      final skus = data['skus'];
      if (skus is List) {
        return skus.cast<Map<String, dynamic>>();
      }
      final records = data['records'];
      if (records is List) {
        return records.cast<Map<String, dynamic>>();
      }
    }
    return [];
  }

  Future<List<Map<String, dynamic>>> getSellerProducts(String sellerId) async {
    final result = await getMyProducts();
    final data = result['data'];
    if (data is Map<String, dynamic>) {
      final records = data['records'];
      if (records is List) {
        return records.cast<Map<String, dynamic>>();
      }
    }
    if (data is List) {
      return data.cast<Map<String, dynamic>>();
    }
    return [];
  }
}

@riverpod
ProductRepository productRepository(Ref ref) {
  return ProductRepository(ref.watch(dioProvider));
}
