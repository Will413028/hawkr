import 'package:hawkr_seller/shared/icons/app_icon_colors.dart';
import 'package:hawkr_seller/shared/icons/app_icons.dart';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart' show Clipboard, ClipboardData;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_screenutil/flutter_screenutil.dart';
import 'package:go_router/go_router.dart';

import '../../../../core/codemeta/code_meta.dart';
import '../../../../core/theme/app_colors.dart';
import '../../../../core/theme/app_typography.dart';
import '../../../../shared/utils/floating_toast.dart';
import '../../../../shared/widgets/hk_icon.dart';
import '../../data/after_sale_model.dart';
import '../../data/after_sale_repository.dart';
import '../../data/order_model.dart';
import '../../data/order_repository.dart';
import '../../data/seller_after_sale_lookup.dart';
import '../after_sales_confirm_receipt_dialog.dart';
import '../after_sales_resolve_sheet.dart';
import 'pill_button.dart';

typedef OnSetOrderLoading = void Function(String orderId, bool loading);
typedef OnReload = void Function();

/// 卡片底部行：分隔線 + 單號（靠左）+ 操作按鈕群（靠右）。
///
/// 從 [OrderInfoColumn] 拆出後，放在卡片層作為兄弟元素，
/// 使單號能與頭像左對齊，而非與資訊欄對齊。
class OrderBottomRow extends ConsumerWidget {
  const OrderBottomRow({
    super.key,
    required this.order,
    required this.onSetLoading,
    required this.onReload,
  });

  final OrderSummary order;
  final OnSetOrderLoading onSetLoading;
  final OnReload onReload;

  String _orderId() => order.orderSn.isNotEmpty ? order.orderSn : order.id;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final displayId = _orderId();

    void onDetailTap() => context.push('/orders/matched/detail', extra: order);

    final lookup = ref.watch(sellerAfterSaleLookupProvider);
    final afterSale = lookup.value?[displayId];
    final canResolve = afterSale != null && afterSale.status == '0';
    final canConfirmReturn =
        afterSale != null && AfterSaleStatus.canConfirmReturnReceipt(afterSale);

    final reference = '訂單 ${displayId.isEmpty ? '—' : displayId}';
    final referenceStyle = AppTypography.meta.copyWith(
      color: AppColors.textSecondary,
    );
    final detail = PillButton(
      label: '細節',
      color: AppColors.primary,
      onTap: onDetailTap,
    );

    return LayoutBuilder(
      builder: (context, constraints) {
        double textWidth(String text, TextStyle style) {
          final painter = TextPainter(
            text: TextSpan(text: text, style: style),
            textDirection: Directionality.of(context),
            textScaler: MediaQuery.textScalerOf(context),
          )..layout();
          final width = painter.width;
          painter.dispose();
          return width;
        }

        final detailWidth =
            (textWidth(
                      '細節',
                      AppTypography.meta.copyWith(fontWeight: FontWeight.w500),
                    ) +
                    24.w)
                .clamp(48.0, double.infinity);
        final inlineDetail =
            textWidth(reference, referenceStyle) + 48 + 8.w + detailWidth <=
            constraints.maxWidth;
        final actions = <Widget>[
          if (!inlineDetail) detail,
          if (canResolve)
            PillButton(
              label: '售後申請',
              color: AppColors.error,
              onTap: () => _showResolve(context, ref, afterSale),
            ),
          if (canConfirmReturn)
            PillButton(
              label: '確認收貨',
              color: AppColors.warning,
              onTap: () => _showConfirmReturnReceipt(context, ref, afterSale),
            ),
        ];

        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    reference,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: referenceStyle,
                  ),
                ),
                IconButton(
                  onPressed: displayId.isEmpty
                      ? null
                      : () {
                          Clipboard.setData(ClipboardData(text: displayId));
                          FloatingToast.show(
                            context,
                            '已複製單號',
                            icon: AppIcons.check,
                          );
                        },
                  tooltip: '複製訂單編號',
                  constraints: const BoxConstraints.tightFor(
                    width: 48,
                    height: 48,
                  ),
                  padding: EdgeInsets.zero,
                  icon: HkIcon(
                    HkIconName.copy,
                    size: 18.sp,
                    color: AppIconColors.active,
                  ),
                ),
                if (inlineDetail) ...[SizedBox(width: 8.w), detail],
              ],
            ),
            if (actions.isNotEmpty)
              Align(
                alignment: Alignment.centerRight,
                child: Wrap(
                  spacing: 8.w,
                  runSpacing: 4.h,
                  alignment: WrapAlignment.end,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: actions,
                ),
              ),
          ],
        );
      },
    );
  }

  /// 售後申請 — 內聯彈 resolve sheet，提交決策後刷新列表與 lookup 快取。
  /// 複製自 after_sales_screen._AfterSaleCard._showResolve，改用 [onReload]
  /// 作為刷新鉤子並 invalidate [sellerAfterSaleLookupProvider] 讓
  /// 訂單卡按鈕狀態即時同步（避免決策後仍顯示「售後申請」）。
  Future<void> _showResolve(
    BuildContext context,
    WidgetRef ref,
    AfterSaleCase afterSale,
  ) async {
    final orderId = _orderId();
    onSetLoading(orderId, true);
    late final AfterSaleCase detail;
    var sellerShipmentPhotoUrls = order.shipmentPhotoUrls;
    var buyerReceiptPhotoUrls = order.receiptPhotoUrls;
    try {
      detail = await ref
          .read(afterSaleRepositoryProvider)
          .getAfterSaleDetail(afterSale.caseNo);
      if (sellerShipmentPhotoUrls.isEmpty || buyerReceiptPhotoUrls.isEmpty) {
        try {
          final orderDetail = await ref
              .read(orderRepositoryProvider)
              .fetchMatchedOrderDetails(
                orderSn: detail.orderNo.isNotEmpty ? detail.orderNo : orderId,
              );
          if (sellerShipmentPhotoUrls.isEmpty) {
            sellerShipmentPhotoUrls = orderDetail.shipmentPhotoUrls;
          }
          if (buyerReceiptPhotoUrls.isEmpty) {
            buyerReceiptPhotoUrls = orderDetail.receiptPhotoUrls;
          }
        } catch (_) {}
      }
    } catch (_) {
      if (context.mounted) {
        FloatingToast.show(context, '載入售後詳情失敗', isSuccess: false);
      }
      onSetLoading(orderId, false);
      return;
    }
    onSetLoading(orderId, false);
    if (!context.mounted) return;

    showAfterSalesResolveSheet(
      context: context,
      afterSaleCase: detail,
      orderNo: detail.orderNo,
      refundableAmount: detail.refundableAmount,
      allowedReturnShippingMethod: order.shippingMethod,
      sellerShipmentPhotoUrls: sellerShipmentPhotoUrls,
      buyerReceiptPhotoUrls: buyerReceiptPhotoUrls,
      onSubmit: (data) async {
        try {
          final result = await ref
              .read(afterSaleRepositoryProvider)
              .resolve(
                detail.caseNo,
                resolutionType: data['resolutionType'] as String,
                returnShippingMethod: data['returnShippingMethod'] as String?,
                refundAmount: data['refundAmount'] as String?,
                couponAmount: data['couponAmount'] as String?,
                couponMinSpend: data['couponMinSpend'] as String?,
                couponMessage: data['couponMessage'] as String?,
                rejectReason: data['rejectReason'] as String?,
                rejectMessage: data['rejectMessage'] as String?,
              );
          ref.invalidate(sellerAfterSaleLookupProvider);
          onReload();
          if (context.mounted) {
            final resType = data['resolutionType'] as String;
            final shipMethod = data['returnShippingMethod'] as String?;
            final isTaqbin = shipMethod == ShippingMethod.taqbin.value;
            final is711 =
                shipMethod == ShippingMethod.sevenElevenStorePickup.value;
            final shipNo = result.returnShipmentNo;

            if (resType == AfterSaleResolutionType.returnRefund.value) {
              if (isTaqbin) {
                FloatingToast.show(
                  context,
                  '已預約黑貓上門取件${shipNo.isNotEmpty ? '\n取貨住址已建立' : ''}',
                );
              } else if (is711) {
                FloatingToast.show(
                  context,
                  '已產生 7-11 退貨代碼${shipNo.isNotEmpty ? '\n代碼：$shipNo' : ''}',
                );
              } else {
                FloatingToast.show(context, '已建立退貨物流單');
              }
            } else {
              FloatingToast.show(context, '已提交處理決策，款項將原路退還');
            }
          }
        } catch (e) {
          if (context.mounted) {
            FloatingToast.show(context, '提交失敗：$e');
          }
        }
      },
    );
  }

  Future<void> _showConfirmReturnReceipt(
    BuildContext context,
    WidgetRef ref,
    AfterSaleCase afterSale,
  ) async {
    final orderId = _orderId();
    onSetLoading(orderId, true);
    late final AfterSaleCase detail;
    try {
      detail = await ref
          .read(afterSaleRepositoryProvider)
          .getAfterSaleDetail(afterSale.caseNo);
    } catch (_) {
      if (context.mounted) {
        FloatingToast.show(context, '載入售後詳情失敗', isSuccess: false);
      }
      onSetLoading(orderId, false);
      return;
    }
    onSetLoading(orderId, false);
    if (!context.mounted) return;

    await showAfterSaleConfirmReceiptDialog(
      context: context,
      afterSaleCase: detail,
      onSubmit: (data) async {
        onSetLoading(orderId, true);
        try {
          await ref
              .read(afterSaleRepositoryProvider)
              .confirmReceipt(
                detail.caseNo,
                actualRefundAmount: data.actualRefundAmount,
                deductionReason: data.deductionReason,
                inspectionNote: data.inspectionNote,
                inspectionPhotoTokens: data.inspectionPhotoTokens,
              );
          ref.invalidate(sellerAfterSaleLookupProvider);
          onReload();
          if (context.mounted) {
            FloatingToast.show(context, '已確認收貨，退款處理中');
          }
        } catch (_) {
          if (context.mounted) {
            FloatingToast.show(context, '確認收貨失敗', isSuccess: false);
          }
          rethrow;
        } finally {
          onSetLoading(orderId, false);
        }
      },
    );
  }
}
