import 'package:flutter/material.dart';

import '../../../core/theme/app_colors.dart';
import '../../../shared/widgets/hk_icon.dart';
import '../data/order_model.dart';

/// 賣家端訂單詳情與列表共用的狀態視覺規格。
@immutable
class OrderStatusPresentation {
  const OrderStatusPresentation({
    required this.label,
    required this.description,
    required this.icon,
    required this.color,
    required this.softColor,
  });

  final String label;
  final String description;
  final HkIconName icon;
  final Color color;
  final Color softColor;

  static OrderStatusPresentation fromOrder(
    OrderSummary? order, {
    int? statusCode,
  }) {
    final code = statusCode ?? order?.statusCode ?? 0;
    final fallback = order?.statusSummary.trim() ?? '';
    String description(String value) => fallback.isNotEmpty ? fallback : value;
    return switch (code) {
      0 => OrderStatusPresentation(
        label: '待付款',
        description: description('買家尚未完成付款，暫時不需備貨。'),
        icon: HkIconName.clock,
        color: AppColors.warningText,
        softColor: AppColors.warningSoft,
      ),
      10 => OrderStatusPresentation(
        label: '已付款',
        description: description('請確認商品庫存並建立物流。'),
        icon: HkIconName.payment,
        color: AppColors.brandPrimaryStrong,
        softColor: AppColors.primarySoft,
      ),
      20 => OrderStatusPresentation(
        label: '待出貨',
        description: description('請在處理期限內完成包裝與交寄。'),
        icon: HkIconName.inventory,
        color: AppColors.brandPrimaryStrong,
        softColor: AppColors.primarySoft,
      ),
      30 => OrderStatusPresentation(
        label: '配送中',
        description: description('包裹配送中，請留意物流更新。'),
        icon: HkIconName.truck,
        color: AppColors.info,
        softColor: AppColors.infoSoft,
      ),
      32 => OrderStatusPresentation(
        label: '待取貨',
        description: description('包裹已到門市，等待買家取貨。'),
        icon: HkIconName.truck,
        color: AppColors.info,
        softColor: AppColors.infoSoft,
      ),
      35 => OrderStatusPresentation(
        label: '物流異常',
        description: description('配送遇到異常，請盡快查核並處理。'),
        icon: HkIconName.warning,
        color: AppColors.error,
        softColor: AppColors.dangerSoft,
      ),
      40 => OrderStatusPresentation(
        label: '已送達',
        description: description('商品已送達，等待買家確認收貨。'),
        icon: HkIconName.check,
        color: AppColors.success,
        softColor: AppColors.successSoft,
      ),
      50 => OrderStatusPresentation(
        label: '已完成',
        description: description('交易已完成並進入歷史訂單。'),
        icon: HkIconName.check,
        color: AppColors.success,
        softColor: AppColors.successSoft,
      ),
      60 => OrderStatusPresentation(
        label: '部分退款',
        description: description('部分商品已進入退款流程。'),
        icon: HkIconName.swap,
        color: AppColors.error,
        softColor: AppColors.dangerSoft,
      ),
      70 => OrderStatusPresentation(
        label: '全額退款',
        description: description('全額退款流程已更新。'),
        icon: HkIconName.returnOrder,
        color: AppColors.textSecondary,
        softColor: AppColors.surfaceMuted,
      ),
      80 => OrderStatusPresentation(
        label: '已取消',
        description: description(_cancelDescription(order)),
        icon: HkIconName.close,
        color: AppColors.textSecondary,
        softColor: AppColors.surfaceMuted,
      ),
      _ => OrderStatusPresentation(
        label: '狀態更新中',
        description: description('訂單狀態尚未同步完成，請稍後重新整理。'),
        icon: HkIconName.receipt,
        color: AppColors.textSecondary,
        softColor: AppColors.surfaceMuted,
      ),
    };
  }

  static String _cancelDescription(OrderSummary? order) =>
      switch (order?.cancelReason) {
        '9101' => '買家未在期限內付款，系統已自動取消。',
        '9102' => '訂單未在期限內出貨，系統已自動取消。',
        '9201' => '因天災影響無法配送，訂單已取消。',
        '9202' => '因商品備貨不足，訂單已取消。',
        '9203' => '因商品品質未達標準，訂單已取消。',
        '9204' => '已建議買家拆單，原訂單已取消。',
        '9299' =>
          order?.cancelRemark.trim().isNotEmpty == true
              ? '取消原因：${order!.cancelRemark.trim()}'
              : '訂單已取消。',
        _ => '訂單已取消，請查看付款與退款資訊。',
      };
}
