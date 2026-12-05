import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_screenutil/flutter_screenutil.dart';

import '../../../../core/theme/app_colors.dart';
import '../../../../core/theme/app_typography.dart';
import '../../data/order_model.dart';
import '../../../../shared/time/taipei_display.dart';

/// 單號與按鈕群已搬至 [OrderBottomRow]。
class OrderInfoColumn extends ConsumerWidget {
  const OrderInfoColumn({super.key, required this.order});

  final OrderSummary order;

  String _formatDate(String raw, TaipeiDisplay t) {
    final formatted = tryFormatOrderInfoDate(raw);
    return formatted == null ? raw : t.labeled(formatted);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final displayTime = _formatDate(order.dateTime, context.taipeiDisplay);
    final buyerName = order.recipientName.isNotEmpty
        ? order.recipientName
        : order.buyerName.isNotEmpty
        ? order.buyerName
        : '買家';
    final nameStyle = AppTypography.body.copyWith(height: 24 / 14);
    final timeStyle = AppTypography.meta.copyWith(
      color: AppColors.textSecondary,
      height: 1.67,
    );
    final buyer = Text(
      buyerName,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: nameStyle,
    );
    final time = Text(displayTime, style: timeStyle);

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

        final inlineTime =
            displayTime.isNotEmpty &&
            textWidth(buyerName, nameStyle) +
                    8.w +
                    textWidth(displayTime, timeStyle) <=
                constraints.maxWidth;

        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            if (inlineTime)
              Row(
                children: [
                  Expanded(child: buyer),
                  SizedBox(width: 8.w),
                  time,
                ],
              )
            else ...[
              buyer,
              if (displayTime.isNotEmpty) time,
            ],
          ],
        );
      },
    );
  }
}

/// 訂單時間字串（ISO、10 位秒數或 13 位毫秒數）轉臺北時間 `yyyy/MM/dd HH:mm`。
@visibleForTesting
String formatOrderInfoDate(String raw) => tryFormatOrderInfoDate(raw) ?? raw;

/// 解析失敗回 null；空字串回 null（沒有日期可顯示）。
String? tryFormatOrderInfoDate(String raw) {
  return TaipeiDisplay.plainIso(raw);
}
