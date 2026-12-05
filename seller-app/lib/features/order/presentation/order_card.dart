import 'package:hawkr_seller/shared/icons/app_icon_colors.dart';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_screenutil/flutter_screenutil.dart';

import '../../../core/theme/app_colors.dart';
import '../../../core/theme/app_typography.dart';
import '../../../shared/widgets/fruit_spinner.dart';
import '../../../shared/widgets/hk_icon.dart';
import '../data/order_model.dart';
import '../data/seller_after_sale_lookup.dart';
import 'order_card_widgets/order_card_widgets.dart';
import 'order_status_presentation.dart';

/// 訂單列表卡片（可展開）。
///
/// 自己管理 isExpanded 狀態；isLoading / onSetLoading 由外部傳入（
/// list screen 統一追蹤哪些訂單正在操作中）。
class OrderCard extends ConsumerStatefulWidget {
  const OrderCard({
    super.key,
    required this.order,
    required this.isLoading,
    required this.onSetLoading,
    required this.onReload,
  });

  final OrderSummary order;
  final bool isLoading;
  final void Function(String orderId, bool loading) onSetLoading;
  final void Function() onReload;

  @override
  ConsumerState<OrderCard> createState() => _OrderCardState();
}

class _OrderCardState extends ConsumerState<OrderCard> {
  bool _isExpanded = false;

  String get _orderId =>
      widget.order.orderSn.isNotEmpty ? widget.order.orderSn : widget.order.id;

  void _toggleExpanded() => setState(() => _isExpanded = !_isExpanded);

  @override
  Widget build(BuildContext context) {
    final hasAfterSale =
        ref.watch(sellerAfterSaleLookupProvider).value?[_orderId] != null;
    return Stack(
      clipBehavior: Clip.none,
      children: [
        Container(
          margin: EdgeInsets.only(top: 8.h),
          child: Stack(
            clipBehavior: Clip.none,
            children: [
              if (hasAfterSale)
                Positioned(
                  left: 0,
                  right: 0,
                  bottom: 0,
                  height: 25.h,
                  child: _buildDragHandle(),
                ),
              Padding(
                padding: EdgeInsets.only(bottom: 12.h),
                child: Semantics(
                  key: ValueKey('order-card-expand-$_orderId'),
                  container: true,
                  explicitChildNodes: true,
                  button: hasAfterSale,
                  expanded: hasAfterSale && _isExpanded,
                  label: hasAfterSale
                      ? _isExpanded
                            ? '收合訂單 $_orderId'
                            : '展開訂單 $_orderId'
                      : widget.order.title,
                  onTap: hasAfterSale ? _toggleExpanded : null,
                  child: GestureDetector(
                    onTap: hasAfterSale ? _toggleExpanded : null,
                    excludeFromSemantics: true,
                    behavior: HitTestBehavior.opaque,
                    child: Container(
                      decoration: ShapeDecoration(
                        color: AppColors.bgCard,
                        shape: RoundedRectangleBorder(
                          side: BorderSide(
                            width: 1,
                            color: AppColors.cardBorder,
                          ),
                          borderRadius: BorderRadius.circular(16.r),
                        ),
                        shadows: const [
                          BoxShadow(
                            color: AppColors.cardShadow,
                            blurRadius: 2,
                            offset: Offset(0, 1),
                          ),
                        ],
                      ),
                      clipBehavior: Clip.antiAlias,
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          _buildStatusHeader(),

                          Padding(
                            padding: EdgeInsets.fromLTRB(16.w, 12.h, 16.w, 0),
                            child: Row(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                OrderAvatarColumn(order: widget.order),
                                SizedBox(width: 8.w),
                                Expanded(
                                  child: OrderInfoColumn(order: widget.order),
                                ),
                              ],
                            ),
                          ),

                          Padding(
                            padding: EdgeInsets.fromLTRB(16.w, 12.h, 16.w, 0),
                            child: _buildProductSummary(),
                          ),
                          Padding(
                            padding: EdgeInsets.fromLTRB(16.w, 8.h, 16.w, 0),
                            child: const Divider(
                              height: 1,
                              color: AppColors.borderSubtle,
                            ),
                          ),

                          Padding(
                            padding: EdgeInsets.fromLTRB(16.w, 4.h, 16.w, 8.h),
                            child: OrderBottomRow(
                              order: widget.order,
                              onSetLoading: widget.onSetLoading,
                              onReload: widget.onReload,
                            ),
                          ),

                          if (hasAfterSale)
                            ClipRect(
                              child: AnimatedAlign(
                                duration: const Duration(milliseconds: 250),
                                curve: Curves.easeInOut,
                                alignment: Alignment.topCenter,
                                heightFactor: _isExpanded ? 1.0 : 0.0,
                                child: _buildExpandedContent(),
                              ),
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
        if (widget.isLoading)
          Positioned.fill(
            top: 8.h,
            child: Container(
              decoration: BoxDecoration(
                color: AppColors.bgCard.withValues(alpha: 0.7),
                borderRadius: BorderRadius.circular(16.r),
              ),
              child: Center(child: FruitSpinner(size: 40.w)),
            ),
          ),
      ],
    );
  }

  Widget _buildStatusHeader() {
    final visual = OrderStatusPresentation.fromOrder(widget.order);
    return ColoredBox(
      color: visual.softColor,
      child: Padding(
        padding: EdgeInsets.fromLTRB(16.w, 12.h, 16.w, 12.h),
        child: Row(
          children: [
            Container(
              width: 40.w,
              height: 40.w,
              alignment: Alignment.center,
              decoration: BoxDecoration(
                color: AppColors.bgCard,
                shape: BoxShape.circle,
                border: Border.all(color: visual.color.withValues(alpha: 0.2)),
              ),
              child: HkIcon(visual.icon, size: 22.sp, color: visual.color),
            ),
            SizedBox(width: 12.w),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    visual.label,
                    style: AppTypography.productName.copyWith(
                      color: visual.color,
                    ),
                  ),
                  SizedBox(height: 4.h),
                  Text(
                    visual.description,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: AppTypography.metaMuted,
                  ),
                ],
              ),
            ),
            SizedBox(width: 8.w),
            AnimatedRotation(
              turns: _isExpanded ? 0.5 : 0,
              duration: const Duration(milliseconds: 250),
              child: HkIcon(
                HkIconName.chevronDown,
                size: 20.sp,
                color: visual.color,
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildProductSummary() {
    final first = widget.order.items.isEmpty ? null : widget.order.items.first;
    final count = widget.order.items.isEmpty ? 1 : widget.order.items.length;
    final amount = 'NT\$ ${widget.order.totalAmount}';
    final amountStyle = AppTypography.priceTotal.copyWith(
      color: AppColors.brandPrimaryStrong,
    );
    final price = Text(
      amount,
      key: ValueKey('order-card-amount-$_orderId'),
      style: amountStyle,
      textAlign: TextAlign.end,
    );
    return LayoutBuilder(
      builder: (context, constraints) {
        final painter = TextPainter(
          text: TextSpan(text: amount, style: amountStyle),
          textDirection: Directionality.of(context),
          textScaler: MediaQuery.textScalerOf(context),
        )..layout();
        final stackPrice =
            painter.width + 40.w + 12.w + 8.w + 112.w > constraints.maxWidth;
        painter.dispose();
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Container(
                  width: 40.w,
                  height: 40.w,
                  alignment: Alignment.center,
                  decoration: const BoxDecoration(
                    color: AppColors.primarySoft,
                    shape: BoxShape.circle,
                  ),
                  child: HkIcon(
                    HkIconName.goods,
                    size: 22.sp,
                    color: AppIconColors.active,
                  ),
                ),
                SizedBox(width: 12.w),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        first?.name.trim().isNotEmpty == true
                            ? first!.name
                            : widget.order.productName.trim().isNotEmpty
                            ? widget.order.productName
                            : '訂單商品',
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: AppTypography.bodyBold,
                      ),
                      Text('共 $count 件', style: AppTypography.metaMuted),
                    ],
                  ),
                ),
                if (!stackPrice) ...[SizedBox(width: 8.w), price],
              ],
            ),
            if (stackPrice)
              Padding(
                padding: EdgeInsets.only(top: 4.h),
                child: price,
              ),
          ],
        );
      },
    );
  }

  Widget _buildExpandedContent() {
    final lookup = ref.watch(sellerAfterSaleLookupProvider);
    final afterSale = lookup.value?[_orderId];
    if (afterSale != null) {
      return AfterSaleExpandedSection(summary: afterSale);
    }
    return const SizedBox.shrink();
  }

  Widget _buildDragHandle() {
    return GestureDetector(
      onTap: _toggleExpanded,
      excludeFromSemantics: true,
      behavior: HitTestBehavior.opaque,
      child: Container(
        padding: EdgeInsets.only(top: 16.h),
        decoration: ShapeDecoration(
          color: AppColors.bgApp,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.only(
              bottomLeft: Radius.circular(16.r),
              bottomRight: Radius.circular(16.r),
            ),
          ),
          shadows: const [
            BoxShadow(
              color: AppColors.cardShadow,
              blurRadius: 4,
              offset: Offset(0, 4),
            ),
          ],
        ),
        child: Center(
          child: AnimatedRotation(
            turns: _isExpanded ? 0.5 : 0.0,
            duration: const Duration(milliseconds: 250),
            curve: Curves.easeInOut,
            child: HkIcon(
              HkIconName.chevronDown,
              size: 12.w,
              color: AppIconColors.disabled,
            ),
          ),
        ),
      ),
    );
  }
}
