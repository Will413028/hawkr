import 'package:hawkr_buyer/core/l10n/ui_locale.dart';
import 'package:hawkr_api/gen/hawkr/coupon/v1alpha1/coupon.pb.dart';

import 'cart_typography.dart';

import 'package:hawkr_buyer/core/theme/app_colors.dart';
import 'package:hawkr_buyer/core/theme/hk_tokens.dart';
import 'package:hawkr_buyer/shared/icons/app_icon_colors.dart';
import 'package:hawkr_buyer/shared/widgets/hk_icon.dart';
import 'package:hawkr_buyer/shared/icons/app_icons.dart';

import 'dart:async';
import 'dart:convert';
import 'dart:math' as math;

import 'package:hawkr_buyer/core/codemeta/shipping_presentation.dart';
import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:hooks_riverpod/hooks_riverpod.dart';

import 'cart_controller.dart';
import 'cart_state.dart';
import 'store_pickup_form_screen.dart';
import '../../address/data/address_model.dart';
import '../../cart/data/cart_model.dart';

import '../../../core/analytics/analytics_providers.dart';
import '../../../core/analytics/ga4_item.dart';
import '../../../core/analytics/purchase_dedup.dart';
import '../../order/data/order_repository.dart';
import '../../../shared/utils/hk_log.dart';
import '../../../shared/widgets/chat_icon_with_badge.dart';
import '../../../shared/widgets/common_dialog.dart';
import '../../../shared/widgets/hk_empty_state.dart';
import '../../../shared/widgets/hk_button_label.dart';
import '../../../shared/widgets/common_snackbar.dart';
import '../../../config/image_config.dart';
import 'widgets/cart_checkout_action.dart';
import 'widgets/cart_top_bar.dart';

import 'widgets/merchant_group.dart';
import 'widgets/coupon_helpers.dart';
import 'widgets/coupon_selection_sheet.dart';
import 'widgets/merchant_group_card.dart';
import 'widgets/delivery_notes_section.dart';
import 'widgets/payment_details_section.dart';
import 'applied_coupon_refresh.dart';
import '../../seller/data/store_card_display.dart';
import '../../seller/data/store_card_provider.dart';
import 'widgets/shipping_section.dart';
import 'widgets/checkout_payment_sheet.dart';
import 'widgets/address_picker_sheet.dart';
import '../../../shared/widgets/truck_loading_overlay.dart';

import 'package:hawkr_buyer/shared/widgets/hk_brand_loader.dart';

class CartScreen extends ConsumerStatefulWidget {
  const CartScreen({super.key, this.preSelectedSkuId});
  final int? preSelectedSkuId;
  @override
  ConsumerState<CartScreen> createState() => _CartScreenState();
}

class _CartScreenState extends ConsumerState<CartScreen> {
  bool _isOpeningSheet = false;
  bool _isClearing = false;
  bool _couponRefreshing = false;
  final Map<String, Voucher> _appliedCoupons = {};
  late final AppliedCouponRefresh _appliedCouponRefresh;
  ({String storeId, int orderAmount, String campaignId})? _couponRefreshTarget;
  final TextEditingController _deliveryNotesController =
      TextEditingController();
  Future<List<Voucher>>? _couponFuture;
  String _couponCachedSellerId = '';
  int _couponCachedOrderAmount = -1;

  bool _viewCartSent = false;

  @override
  void initState() {
    super.initState();
    _appliedCouponRefresh = AppliedCouponRefresh(
      loadCoupons: ({required storeId, required orderAmount}) => ref
          .read(cartControllerProvider.notifier)
          .loadAvailableCoupons(storeId: storeId, orderAmount: orderAmount),
      onRefreshChanged: (refreshing) {
        if (!mounted || _couponRefreshing == refreshing) return;
        setState(() => _couponRefreshing = refreshing);
      },
      onRefreshed:
          ({
            required campaignId,
            required updatedCoupon,
            required storeId,
            required orderAmount,
            required availableCoupons,
          }) {
            if (!mounted) return;
            setState(() {
              if (updatedCoupon == null) {
                _appliedCoupons.removeWhere(
                  (_, coupon) => coupon.campaign.id == campaignId,
                );
              } else {
                for (final key in _appliedCoupons.keys.toList()) {
                  if (_appliedCoupons[key]?.campaign.id == campaignId) {
                    _appliedCoupons[key] = updatedCoupon;
                  }
                }
              }
              _couponCachedSellerId = storeId;
              _couponCachedOrderAmount = orderAmount;
              _couponFuture = Future.value(availableCoupons);
            });
          },
      onRefreshFailed: ({required campaignId}) {
        if (!mounted) return;
        setState(() {
          for (final key in _appliedCoupons.keys.toList()) {
            final coupon = _appliedCoupons[key];
            if (coupon?.campaign.id == campaignId) {
              _appliedCoupons[key] = Voucher()
                ..mergeFromMessage(coupon!)
                ..clearEstimatedDiscount();
            }
          }
          _couponRefreshTarget = null;
        });
      },
    );
    WidgetsBinding.instance.addPostFrameCallback((_) async {
      _skipRouteTransition();
      await ref.read(cartControllerProvider.future);
      if (!mounted) return;
      await ref
          .read(cartControllerProvider.notifier)
          .initialize(preSelectedSkuId: widget.preSelectedSkuId);
    });
  }

  @override
  void dispose() {
    _appliedCouponRefresh.dispose();
    _deliveryNotesController.dispose();
    super.dispose();
  }

  CartState get _cartState =>
      ref.read(cartControllerProvider).value ?? CartState.initial();
  List<MerchantGroup> get _groups =>
      _cartState.data?.groups ?? const <MerchantGroup>[];
  List<CartItem> get _cartItems => _cartState.data?.items ?? const <CartItem>[];
  Set<int> get _checkedSkuIds => _cartState.checkedSkuIds;
  Map<int, int> get _skuStock =>
      _cartState.data?.stockBySku ?? const <int, int>{};
  List<Address> get _userAddresses => _cartState.userAddresses;
  int? get _selectedAddressId => _cartState.selectedAddressId;
  List<Map<String, dynamic>> get _storePickups => _cartState.storePickups;
  String? get _selectedStorePickupId => _cartState.selectedStorePickupId;
  Map<String, dynamic>? get _validateResult => _cartState.validateResult;
  List<Map<String, dynamic>> get _shippingOptions => _cartState.shippingOptions;
  int get _selectedShippingIdx => _cartState.selectedShippingIndex;
  bool get _validateLoading => _cartState.validateLoading;

  /// 「現在選了哪一種配送」—— 一律問 state，不在本檔重新推導一次。
  CartShippingSelection get _shippingSelection => _cartState.shippingSelection;
  double? get _preciseShippingFee => _cartState.preciseShippingFee;
  DateTime? get _lastValidateTime => _cartState.lastValidatedAt;
  Map<int, String> get _skuProductIds =>
      _cartState.data?.productIdsBySku ?? const <int, String>{};

  void _skipRouteTransition() {
    final route = ModalRoute.of(context);
    if (route == null) return;

    void jumpToEnd(Animation<double>? anim) {
      if (anim == null) return;
      final parent = anim is ProxyAnimation ? anim.parent : anim;
      if (parent is AnimationController) {
        parent.value = 1;
        parent.stop();
      }
    }

    jumpToEnd(route.animation);
    jumpToEnd(route.secondaryAnimation);
  }

  Future<void> _loadUserAddresses() =>
      ref.read(cartControllerProvider.notifier).refreshAddresses();

  Future<void> _loadStorePickups() =>
      ref.read(cartControllerProvider.notifier).refreshStorePickups();

  Map<String, dynamic>? get _selectedStorePickup =>
      _cartState.selectedStorePickup;

  Address? get _selectedAddress => _cartState.selectedAddress;

  Future<void> _loadCartItems() =>
      ref.read(cartControllerProvider.notifier).refresh();

  Future<void> _deleteCartItem(CartItem item) async {
    final itemName = item.title ?? '商品';
    final success = await ref
        .read(cartControllerProvider.notifier)
        .removeItem(item.skuId);
    if (!mounted) return;
    if (success) {
      ref
          .read(analyticsEventsProvider)
          .trackRemoveFromCart(cartItemToGA4Item(item));
      showCommonSnackBar(context, '已從購物車移除「$itemName」');
    } else {
      showCommonSnackBar(context, '刪除失敗，已保留購物車內容');
    }
  }

  String _cartItemKeyFor(CartItem item) {
    final idPart = item.skuId.toString();
    final pricePart = item.price.toStringAsFixed(2);
    return '$idPart::$pricePart::${item.title ?? ''}';
  }

  void _syncCouponMap(List<CartItem> items) {
    final valid = items.map(_cartItemKeyFor).toSet();
    _appliedCoupons.removeWhere((key, _) => !valid.contains(key));
  }

  double get _productTotal {
    return _cartItems
        .where((i) => _checkedSkuIds.contains(i.skuId))
        .fold(0.0, (sum, i) => sum + (i.price * i.count).toDouble());
  }

  double get _shippingTotal {
    return switch (_shippingSelection) {
      ShippingUnselected() => 0.0,
      TieredShippingSelected(:final option) => () {
        if (_preciseShippingFee != null) return _preciseShippingFee!;
        if (option['freeShippingEligible'] == true) return 0.0;
        return double.tryParse(option['fee']?.toString() ?? '0') ?? 0.0;
      }(),
    };
  }

  double get _couponDiscount {
    final coupon = _cartItems
        .where((item) => _checkedSkuIds.contains(item.skuId))
        .map((item) => _appliedCoupons[_cartItemKeyFor(item)])
        .whereType<Voucher>()
        .firstOrNull;
    return coupon == null
        ? 0
        : resolveCouponEffect(coupon, _productTotal)?.deduction ?? 0;
  }

  double get _grandTotal =>
      math.max(0, _productTotal + _shippingTotal - _couponDiscount);

  /// Coupon button is enabled only when exactly one seller is checked and shipping is available.
  bool get _canSelectCoupon {
    final checkedSellerIds = _groups
        .where((g) => g.items.any((i) => _checkedSkuIds.contains(i.skuId)))
        .map((g) => g.storeId)
        .toSet();
    if (checkedSellerIds.length != 1) return false;
    if (_shippingOptions.isEmpty) return false;
    return true;
  }

  /// Returns the storeId of the single checked seller, or null.
  String? get _checkedStoreId {
    final checkedSellerIds = _groups
        .where((g) => g.items.any((i) => _checkedSkuIds.contains(i.skuId)))
        .map((g) => g.storeId)
        .toSet();
    if (checkedSellerIds.length != 1) return null;
    return checkedSellerIds.first;
  }

  /// 取得目前已勾選商品所屬的 storeId（單選模式下所有勾選都是同一個）。
  /// 沒有勾選則回 null。
  void _onGroupCheckChanged(MerchantGroup group, bool checked) {
    ref.read(cartControllerProvider.notifier).selectGroup(group, checked);
  }

  void _onItemCheckChanged(int skuId, bool checked) {
    ref.read(cartControllerProvider.notifier).selectItem(skuId, checked);
  }

  void _triggerValidate() {
    ref.read(cartControllerProvider.notifier).scheduleValidation();
  }

  void _triggerShippingFee() {
    unawaited(ref.read(cartControllerProvider.notifier).calculateShippingFee());
  }

  void _updateCartItemQuantity(CartItem item, int quantity) {
    ref
        .read(cartControllerProvider.notifier)
        .updateQuantity(item.skuId, quantity);
  }

  Future<void> _clearCart() async {
    final confirmed =
        await showCommonDialog(
          context: context,
          title: '確認清空購物車',
          content: '確定要清空整個購物車嗎？此操作無法復原。',
          confirmText: '清空',
          cancelText: '取消',
          confirmColor: AppColors.danger,
        ) ??
        false;

    if (!confirmed) return;

    setState(() {
      _isClearing = true;
      _appliedCoupons.clear();
    });

    final cleared = await ref.read(cartControllerProvider.notifier).clearCart();
    if (!mounted) return;
    setState(() => _isClearing = false);
    if (cleared) {
      showCommonSnackBar(context, '購物車已清空');
    } else {
      showCommonSnackBar(context, '部分商品未能刪除，已保留目前購物車內容');
    }
  }

  Future<List<Voucher>> _loadCoupons() {
    final storeId = _checkedStoreId ?? '';
    final orderAmount = _productTotal.round();
    if (_couponFuture != null &&
        _couponCachedSellerId == storeId &&
        _couponCachedOrderAmount == orderAmount) {
      return _couponFuture!;
    }
    _couponCachedSellerId = storeId;
    _couponCachedOrderAmount = orderAmount;
    final future = ref
        .read(cartControllerProvider.notifier)
        .loadAvailableCoupons(storeId: storeId, orderAmount: orderAmount)
        .catchError((_) => <Voucher>[]);
    _couponFuture = future;
    return future;
  }

  ({String storeId, int orderAmount, String campaignId})?
  _couponRefreshTargetFor(CartState state) {
    final data = state.data;
    if (data == null) return null;
    final checkedItems = data.items
        .where((item) => state.checkedSkuIds.contains(item.skuId))
        .toList();
    if (checkedItems.isEmpty) return null;
    final checkedGroups = data.groups
        .where(
          (group) => group.items.any(
            (item) => state.checkedSkuIds.contains(item.skuId),
          ),
        )
        .toList();
    if (checkedGroups.length != 1) return null;
    final coupon = checkedItems
        .map((item) => _appliedCoupons[_cartItemKeyFor(item)])
        .whereType<Voucher>()
        .firstOrNull;
    if (coupon == null) return null;
    final orderAmount = checkedItems
        .fold<double>(0, (total, item) => total + item.price * item.count)
        .round();
    if (orderAmount <= 0) return null;
    return (
      storeId: checkedGroups.single.storeId,
      orderAmount: orderAmount,
      campaignId: coupon.campaign.id,
    );
  }

  void _scheduleAppliedCouponRefresh(CartState state) {
    final target = _couponRefreshTargetFor(state);
    if (target == null) {
      _couponRefreshTarget = null;
      _appliedCouponRefresh.cancel();
      return;
    }
    if (_couponRefreshTarget == target) return;
    _couponRefreshTarget = target;
    _couponFuture = null;
    _couponCachedSellerId = '';
    _couponCachedOrderAmount = -1;
    _appliedCouponRefresh.schedule(
      storeId: target.storeId,
      orderAmount: target.orderAmount,
      campaignId: target.campaignId,
    );
  }

  Future<Voucher?> _showCouponSheet() async {
    final future = _loadCoupons();
    final selected = await showModalBottomSheet<Voucher>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(16)),
      ),
      builder: (ctx) => CouponSelectionSheet(
        couponsFuture: future,
        initiallySelectedId: null,
      ),
    );
    if (!mounted || selected == null) return null;
    setState(() {
      for (final item in _cartItems) {
        if (_checkedSkuIds.contains(item.skuId)) {
          _appliedCoupons[_cartItemKeyFor(item)] = selected;
        }
      }
      _couponRefreshTarget = _couponRefreshTargetFor(_cartState);
    });
    final title = couponDisplayTitle(selected);
    showCommonSnackBar(context, '已套用優惠券：$title');
    return selected;
  }

  void _openPaymentSheet() {
    if (_isOpeningSheet) return;
    if (_cartState.checkoutPending) {
      showCommonSnackBar(context, '正在更新商品與配送資訊，請稍候');
      return;
    }
    final selectedItems = _cartItems
        .where((it) => _checkedSkuIds.contains(it.skuId))
        .toList();
    if (selectedItems.isEmpty) {
      showCommonSnackBar(context, '請先勾選要結帳的商品');
      return;
    }
    final selection = _shippingSelection;
    final ShippingPresentation shipping;
    final Map<String, dynamic> shippingOption;
    switch (selection) {
      case ShippingUnselected():
        showCommonSnackBar(context, '請等待配送選項載入');
        return;
      case TieredShippingSelected(:final option):
        shippingOption = option;
        shipping = shippingPresentationOf(option['shippingMethod']?.toString());
        switch (shipping) {
          case ShippingPresentation.cvsStorePickup:
            if (_selectedStorePickupId == null) {
              showCommonSnackBar(context, '請先選擇取貨門市');
              return;
            }
          case ShippingPresentation.homeDelivery:
            if (_selectedAddressId == null) {
              showCommonSnackBar(context, '請先選擇收件地址');
              return;
            }
          case ShippingPresentation.unsupported:
            showCommonSnackBar(context, '此配送方式暫不支援，請改選其他配送方式');
            return;
        }
    }
    final stale =
        _lastValidateTime == null ||
        DateTime.now().difference(_lastValidateTime!).inSeconds > 60;
    if (stale) {
      _triggerValidate();
      showCommonSnackBar(context, '正在重新驗證商品資訊，請稍候再試');
      return;
    }

    ref
        .read(analyticsEventsProvider)
        .trackBeginCheckout(selectedItems.map(cartItemToGA4Item).toList());

    _isOpeningSheet = true;
    final selectedCoupon = selectedItems
        .map((item) => _appliedCoupons[_cartItemKeyFor(item)])
        .whereType<Voucher>()
        .firstOrNull;
    final appliedCouponId = selectedCoupon?.campaign.id ?? '';

    showCheckoutPaymentSheet(
      context: context,
      params: CheckoutParams(
        selectedItems: selectedItems,
        shippingOption: shippingOption,
        selectedAddress: shipping.usesRecipientAddress
            ? _selectedAddress
            : null,
        selectedStorePickup: shipping == ShippingPresentation.cvsStorePickup
            ? _selectedStorePickup
            : null,
        skuProductIds: _skuProductIds,
        deliveryNotesText: _deliveryNotesController.text,
        appliedCouponId: appliedCouponId,
        couponDiscount: _couponDiscount,
        canSelectCoupon: _canSelectCoupon,
      ),
      callbacks: CheckoutCallbacks(
        onShowCouponSheet: _showCouponSheet,
        onReloadCart: _loadCartItems,
        onTriggerShippingFee: _triggerShippingFee,
        onClearCoupons: () => setState(() => _appliedCoupons.clear()),
        onNavigateToOrders: () {
          if (mounted) context.go('/?tab=3');
        },
        onNavigateHome: () {
          if (mounted) context.go('/?tab=0');
        },
        onInvalidateCartCount: () => ref.invalidate(cartCountProvider),
        onPaymentSucceeded: (orderNo) async {
          if (orderNo.isEmpty || !markPurchaseTracked(orderNo)) return;
          try {
            final order = await ref
                .read(orderRepositoryProvider)
                .getOrderDetail(orderNo);
            ref.read(analyticsEventsProvider).trackPurchase(order);
          } catch (_) {
            HKLog.logW('[GA4] purchase fetch failed for orderNo=$orderNo');
          }
        },
      ),
    ).whenComplete(() {
      _isOpeningSheet = false;
    });
  }

  ImageProvider? _resolveImageProvider(String? source) {
    if (source == null) return null;
    final raw = source.trim();
    if (raw.isEmpty || raw.toLowerCase() == 'null') return null;
    if (raw.startsWith('data:image')) {
      final comma = raw.indexOf(',');
      final dataPart = comma >= 0 ? raw.substring(comma + 1) : raw;
      try {
        final bytes = base64Decode(dataPart.replaceAll(RegExp(r'\s'), ''));
        if (bytes.isNotEmpty) return MemoryImage(bytes);
      } catch (_) {
        return null;
      }
    }
    if (raw.startsWith('//')) {
      return NetworkImage(
        ImageConfig.urlFor('https:$raw', ImageScene.avatarSmall),
      );
    }
    if (raw.contains('://')) {
      return NetworkImage(ImageConfig.urlFor(raw, ImageScene.avatarSmall));
    }
    final cleaned = raw.replaceAll(RegExp(r'\s'), '');
    final base64Pattern = RegExp(r'^[A-Za-z0-9+/=]+$');
    final bool looksBase64 =
        cleaned.length > 24 &&
        cleaned.length % 4 == 0 &&
        base64Pattern.hasMatch(cleaned);
    if (looksBase64) {
      try {
        final bytes = base64Decode(cleaned);
        if (bytes.isNotEmpty) return MemoryImage(bytes);
      } catch (_) {}
    }
    return null;
  }

  /// handler.CartGroupResponse.logoUrl — 直接使用 API 回傳的值
  String? _sellerAvatarUrl(String storeId, {String? groupLogoUrl}) {
    if (groupLogoUrl != null &&
        groupLogoUrl.isNotEmpty &&
        groupLogoUrl.toLowerCase() != 'null') {
      return _sanitizeImageUrl(groupLogoUrl);
    }
    return null;
  }

  /// Fix malformed double-prefixed URLs like
  /// `https://media.example.com/https://lh3.googleusercontent.com/...`
  static String _sanitizeImageUrl(String url) {
    final idx = url.indexOf('http', 1);
    if (idx > 0 && url.substring(idx).startsWith('http')) {
      return url.substring(idx);
    }
    return url;
  }

  @override
  Widget build(BuildContext context) {
    final cartAsync = ref.watch(cartControllerProvider);
    final visibleState = cartAsync.value;
    ref.listen(cartControllerProvider, (previous, next) {
      final nextState = next.value;
      if (nextState == null) return;
      final items = nextState.data?.items ?? const <CartItem>[];
      _syncCouponMap(items);
      _scheduleAppliedCouponRefresh(nextState);
      if (!_viewCartSent && items.isNotEmpty) {
        _viewCartSent = true;
        ref
            .read(analyticsEventsProvider)
            .trackViewCart(items.map(cartItemToGA4Item).toList());
      }

      final problem = nextState.problem;
      if (problem != null &&
          previous?.value?.problem?.revision != problem.revision) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) showCommonSnackBar(context, problem.message);
        });
      }
    });

    return Stack(
      children: [
        Scaffold(
          backgroundColor: AppColors.bgPrimary,
          body: SafeArea(
            top: false,
            child: Column(
              children: [
                CartTopBar(
                  onBack: () => context.pop(),
                  onClear: _cartItems.isNotEmpty ? _clearCart : null,
                  chatAction: const ChatIconWithBadge(),
                ),

                Expanded(
                  child: cartAsync.isLoading && visibleState == null
                      ? const Center(
                          key: ValueKey('cart-initial-loading'),
                          child: HkBrandLoader(size: HkBrandLoader.page),
                        )
                      : (visibleState?.status == CartContentStatus.failure ||
                            cartAsync.hasError)
                      ? Center(
                          key: const ValueKey('cart-load-error'),
                          child: Padding(
                            padding: const EdgeInsets.all(HkSpace.xl),
                            child: Column(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Text(
                                  visibleState?.problem?.message ??
                                      '購物車載入失敗，請稍後再試',
                                  textAlign: TextAlign.center,
                                  style: CartTypography.body,
                                ),
                                const SizedBox(height: HkSpace.md),
                                FilledButton(
                                  onPressed: _loadCartItems,
                                  style: FilledButton.styleFrom(
                                    textStyle: CartTypography.button,
                                  ),
                                  child: const HkButtonLabel('重試'),
                                ),
                              ],
                            ),
                          ),
                        )
                      : _cartItems.isEmpty
                      ? const HkEmptyState(
                          key: ValueKey('cart-empty-state'),
                          iconKey: ValueKey('cart-empty-state-icon'),
                          icon: HkIconName.emptyProducts,
                          message: '購物車是空的',
                        )
                      : LayoutBuilder(
                          builder: (context, constraints) => Align(
                            alignment: Alignment.topCenter,
                            child: SizedBox(
                              width: math.min(
                                constraints.maxWidth,
                                HkControl.chromeMaxWidth,
                              ),
                              child: ListView(
                                key: const PageStorageKey<String>(
                                  'cart-content-list',
                                ),
                                padding: const EdgeInsets.symmetric(
                                  vertical: HkSpace.md,
                                ),
                                children: [
                                  if (visibleState?.problem?.kind ==
                                      CartProblemKind.staleData)
                                    Container(
                                      key: const ValueKey(
                                        'cart-stale-data-error',
                                      ),
                                      margin: const EdgeInsets.fromLTRB(
                                        HkSpace.lg,
                                        0,
                                        HkSpace.lg,
                                        HkSpace.sm,
                                      ),
                                      padding: const EdgeInsets.all(HkSpace.md),
                                      decoration: BoxDecoration(
                                        color: AppColors.warningSoft,
                                        borderRadius: BorderRadius.circular(
                                          HkRadius.md,
                                        ),
                                      ),
                                      child: Row(
                                        children: [
                                          const Icon(
                                            AppIcons.infoOutline,
                                            color: AppIconColors.warningText,
                                          ),
                                          const SizedBox(width: HkSpace.sm),
                                          Expanded(
                                            child: Text(
                                              visibleState!.problem!.message,
                                              style: CartTypography.body,
                                            ),
                                          ),
                                          TextButton(
                                            onPressed: _loadCartItems,
                                            style: FilledButton.styleFrom(
                                              textStyle: CartTypography.button,
                                            ),
                                            child: const HkButtonLabel('重試'),
                                          ),
                                        ],
                                      ),
                                    ),
                                  ..._groups.map((group) {
                                    final card = ref
                                        .watch(storeCardProvider(group.storeId))
                                        .value;
                                    return MerchantGroupCard(
                                      group: group,
                                      storeCode: card != null && card.isOpen
                                          ? card.storeCode
                                          : '',
                                      storeStatusLabel: card?.statusLabel(
                                        ref.watch(uiLocaleProvider),
                                      ),
                                      checkedSkuIds: _checkedSkuIds,
                                      skuStock: _skuStock,
                                      onGroupCheckChanged: _onGroupCheckChanged,
                                      onItemCheckChanged: _onItemCheckChanged,
                                      onQuantityChanged:
                                          _updateCartItemQuantity,
                                      onDeleteItem: (item) {
                                        _appliedCoupons.remove(
                                          _cartItemKeyFor(item),
                                        );
                                        _deleteCartItem(item);
                                      },
                                      resolveImageProvider:
                                          _resolveImageProvider,
                                      sellerAvatarUrl: _sellerAvatarUrl,
                                    );
                                  }),
                                  ShippingSection(
                                    shippingOptions: _shippingOptions,
                                    selectedShippingIdx: _selectedShippingIdx,
                                    validateResult: _validateResult,
                                    validateLoading: _validateLoading,
                                    selectedAddress: _selectedAddress,
                                    userAddresses: _userAddresses,
                                    storePickups: _storePickups,
                                    selectedStorePickupId:
                                        _selectedStorePickupId,
                                    checkedSkuIds: _checkedSkuIds,
                                    onShippingIdxChanged: (idx) {
                                      ref
                                          .read(cartControllerProvider.notifier)
                                          .selectShippingOption(idx);
                                      if (idx < _shippingOptions.length) {
                                        final checkedItems = _cartItems
                                            .where(
                                              (i) => _checkedSkuIds.contains(
                                                i.skuId,
                                              ),
                                            )
                                            .toList();
                                        final shippingTier =
                                            _shippingOptions[idx]['shippingMethod']
                                                ?.toString() ??
                                            '';
                                        ref
                                            .read(analyticsEventsProvider)
                                            .trackAddShippingInfo(
                                              checkedItems
                                                  .map(cartItemToGA4Item)
                                                  .toList(),
                                              shippingTier: shippingTier,
                                            );
                                      }
                                    },
                                    onStorePickupSelected: (id) => ref
                                        .read(cartControllerProvider.notifier)
                                        .selectStorePickup(id),
                                    onExpandedGroupsChanged: (groups) {},
                                    onShowAddressPicker: _showAddressPicker,
                                    onOpenStorePickupForm: _openStorePickupForm,
                                    onAddAddress: () async {
                                      await context.push('/settings/address');
                                      _loadUserAddresses();
                                    },
                                    onRetryValidate: _triggerValidate,
                                  ),
                                  DeliveryNotesSection(
                                    controller: _deliveryNotesController,
                                  ),
                                  PaymentDetailsSection(
                                    productTotal: _productTotal,
                                    shippingTotal: _shippingTotal,
                                    couponDiscount: _couponDiscount,
                                    couponDiscountLoading: _couponRefreshing,
                                    grandTotal: _grandTotal,
                                    canSelectCoupon: _canSelectCoupon,
                                    onSelectCoupon: _showCouponSheet,
                                  ),
                                  CartCheckoutAction(
                                    onPressed:
                                        _checkedStoreId == null ||
                                            _cartState.checkoutPending ||
                                            _shippingOptions.isEmpty
                                        ? null
                                        : _openPaymentSheet,
                                    storeName: _groups
                                        .where(
                                          (group) =>
                                              group.storeId == _checkedStoreId,
                                        )
                                        .firstOrNull
                                        ?.sellerName,
                                    selectedItemCount: _checkedSkuIds.length,
                                    isValidating: _cartState.checkoutPending,
                                  ),
                                ],
                              ),
                            ),
                          ),
                        ),
                ),
              ],
            ),
          ),
        ),
        if (_isClearing)
          Positioned.fill(
            child: Container(
              color: AppColors.textEmphasis.withValues(alpha: 0.35),
              child: const TruckLoadingOverlay(message: '清空購物車中...'),
            ),
          ),
      ],
    );
  }

  /// 打開超商取貨表單（新增或編輯）。
  Future<void> _openStorePickupForm(Map<String, dynamic>? existingStore) async {
    final changed = await showStorePickupFormSheet(
      context,
      existingStore: existingStore,
    );
    if (changed == true && mounted) {
      _loadStorePickups();
    }
  }

  Future<void> _showAddressPicker() async {
    final selected = await showAddressPickerSheet(
      context: context,
      userAddresses: _userAddresses,
      selectedAddressId: _selectedAddressId,
      onAddAddress: () async {
        await context.push('/settings/address');
        _loadUserAddresses();
      },
    );
    if (selected != null && mounted) {
      ref.read(cartControllerProvider.notifier).selectAddress(selected);
    }
  }
}
