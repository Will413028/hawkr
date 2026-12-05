import 'dart:collection';

import 'package:flutter/foundation.dart';

import '../../address/data/address_model.dart';
import '../data/cart_data.dart';

enum CartContentStatus { initial, empty, ready, failure }

enum CartProblemKind { staleData, business }

@immutable
class CartProblem {
  const CartProblem({
    required this.kind,
    required this.message,
    required this.revision,
  });

  final CartProblemKind kind;
  final String message;
  final int revision;
}

/// Immutable state rendered by [CartScreen].
///
/// A problem never replaces [data]. This is what makes a stale-data failure
/// different from a successful empty cart.
@immutable
class CartState {
  CartState({
    required this.status,
    required this.data,
    Set<int> checkedSkuIds = const {},
    this.isRefreshing = false,
    this.problem,
    List<Address> userAddresses = const [],
    this.selectedAddressId,
    Map<String, dynamic>? validateResult,
    List<String> deliveryTempIntersection = const [],
    this.validateLoading = false,
    this.lastValidatedAt,
    Set<int> updatingSkuIds = const {},
  }) : checkedSkuIds = Set<int>.unmodifiable(checkedSkuIds),
       userAddresses = List<Address>.unmodifiable(userAddresses),
       validateResult = validateResult == null
           ? null
           : UnmodifiableMapView<String, dynamic>(Map.of(validateResult)),
       deliveryTempIntersection = List<String>.unmodifiable(
         deliveryTempIntersection,
       ),
       updatingSkuIds = Set<int>.unmodifiable(updatingSkuIds);

  factory CartState.initial() =>
      CartState(status: CartContentStatus.initial, data: null);

  factory CartState.fromData(
    CartData data, {
    Set<int> checkedSkuIds = const {},
  }) => CartState(
    status: data.isEmpty ? CartContentStatus.empty : CartContentStatus.ready,
    data: data,
    checkedSkuIds: checkedSkuIds,
  );

  factory CartState.failure(CartProblem problem) => CartState(
    status: CartContentStatus.failure,
    data: null,
    problem: problem,
  );

  final CartContentStatus status;
  final CartData? data;
  final Set<int> checkedSkuIds;
  final bool isRefreshing;
  final CartProblem? problem;
  final List<Address> userAddresses;
  final int? selectedAddressId;
  final Map<String, dynamic>? validateResult;
  final List<String> deliveryTempIntersection;

  final bool validateLoading;

  /// The checkout snapshot must finish syncing before review can open.
  bool get checkoutPending =>
      isRefreshing || updatingSkuIds.isNotEmpty || validateLoading;
  final DateTime? lastValidatedAt;
  final Set<int> updatingSkuIds;

  int get itemCount => data?.itemCount ?? 0;

  Address? get selectedAddress {
    final id = selectedAddressId;
    if (id == null) return null;
    for (final address in userAddresses) {
      if (address.id == id) return address;
    }
    return null;
  }

  String? get deliveryTemp => deliveryTempIntersection.length == 1
      ? deliveryTempIntersection.first
      : null;

  CartState copyWith({
    CartContentStatus? status,
    Object? data = _notProvided,
    Set<int>? checkedSkuIds,
    bool? isRefreshing,
    Object? problem = _notProvided,
    List<Address>? userAddresses,
    Object? selectedAddressId = _notProvided,
    Object? validateResult = _notProvided,
    List<String>? deliveryTempIntersection,
    bool? validateLoading,
    Object? lastValidatedAt = _notProvided,
    Set<int>? updatingSkuIds,
  }) => CartState(
    status: status ?? this.status,
    data: identical(data, _notProvided) ? this.data : data as CartData?,
    checkedSkuIds: checkedSkuIds ?? this.checkedSkuIds,
    isRefreshing: isRefreshing ?? this.isRefreshing,
    problem: identical(problem, _notProvided)
        ? this.problem
        : problem as CartProblem?,
    userAddresses: userAddresses ?? this.userAddresses,
    selectedAddressId: identical(selectedAddressId, _notProvided)
        ? this.selectedAddressId
        : selectedAddressId as int?,
    validateResult: identical(validateResult, _notProvided)
        ? this.validateResult
        : validateResult as Map<String, dynamic>?,
    deliveryTempIntersection:
        deliveryTempIntersection ?? this.deliveryTempIntersection,
    validateLoading: validateLoading ?? this.validateLoading,
    lastValidatedAt: identical(lastValidatedAt, _notProvided)
        ? this.lastValidatedAt
        : lastValidatedAt as DateTime?,
    updatingSkuIds: updatingSkuIds ?? this.updatingSkuIds,
  );
}

const Object _notProvided = Object();
